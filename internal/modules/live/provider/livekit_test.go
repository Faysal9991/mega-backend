package provider

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Faysal9991/mega-backend/internal/modules/live"
	"github.com/livekit/protocol/auth"
	"github.com/livekit/protocol/livekit"
	"google.golang.org/protobuf/proto"
)

const testSecret = "synthetic-provider-secret-for-tests-only-000000"

func TestLeastPrivilegeTokenClaims(t *testing.T) {
	c := New("https://provider.invalid", "fixture-key", testSecret)
	for _, v := range []struct {
		kind, role  string
		seat        int32
		muted, want bool
	}{{"audio", "host", 0, false, true}, {"audio", "audience", 1, false, true}, {"audio", "audience", 0, false, false}, {"video", "co_host", 0, false, true}, {"video", "moderator", 0, false, false}, {"video", "host", 0, true, false}} {
		token, e := c.Token(live.Grant{Room: live.Room{SessionID: "immutable-session", Kind: v.kind}, Member: live.Member{State: "active", Role: v.role, Seat: v.seat, Muted: v.muted}, Identity: "server-account"}, time.Minute)
		if e != nil {
			t.Fatal(e)
		}
		verifier, e := auth.ParseAPIToken(token)
		if e != nil {
			t.Fatal(e)
		}
		_, claims, e := verifier.Verify(testSecret)
		if e != nil {
			t.Fatal(e)
		}
		g := claims.Video
		if claims.Identity != "server-account" || g.Room != "immutable-session" || !g.RoomJoin || g.RoomAdmin || g.RoomCreate || g.GetCanPublish() != v.want || g.GetCanPublishData() || g.CanUpdateOwnMetadata == nil || *g.CanUpdateOwnMetadata {
			t.Fatal("unsafe token grant")
		}
		if v.want && len(g.CanPublishSources) == 0 {
			t.Fatal("unrestricted source")
		}
		if v.kind == "audio" && v.want && (len(g.CanPublishSources) != 1 || g.CanPublishSources[0] != "microphone") {
			t.Fatal("audio camera grant")
		}
	}
}
func signed(t *testing.T, body []byte) *http.Request {
	t.Helper()
	sum := sha256.Sum256(body)
	token, e := auth.NewAccessToken("fixture-key", testSecret).SetSha256(base64.StdEncoding.EncodeToString(sum[:])).SetValidFor(time.Minute).ToJWT()
	if e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest("POST", "/webhook", bytes.NewReader(body))
	r.Header.Set("Authorization", token)
	return r
}
func TestOfficialWebhookSignatureAndBodyBinding(t *testing.T) {
	c := New("https://provider.invalid", "fixture-key", testSecret)
	body := []byte(`{"event":"participant_joined","id":"event-1","createdAt":"1795560000","room":{"name":"session","sid":"RM_1"},"participant":{"identity":"account","sid":"PA_1"}}`)
	r := signed(t, body)
	v, e := c.Verify(r)
	if e != nil || v.ID != "event-1" || v.ParticipantSID != "PA_1" {
		t.Fatal(v, e)
	}
	r = signed(t, body)
	r.Body = http.NoBody
	if _, e := c.Verify(r); e == nil {
		t.Fatal("unsigned body mutation accepted")
	}
	r = signed(t, body)
	r.Header.Set("Authorization", "invalid")
	if _, e := c.Verify(r); e == nil {
		t.Fatal("invalid signature")
	}
	r = signed(t, body)
	r.Header.Add("Authorization", "duplicate")
	if _, e := c.Verify(r); e == nil {
		t.Fatal("duplicate authorization")
	}
}
func TestProviderTimeoutAndRemovalIdempotency(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "RemoveParticipant") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"code":"not_found","msg":"fixture absent"}`))
			return
		}
		select {
		case <-r.Context().Done():
		case <-time.After(150 * time.Millisecond):
		}
	}))
	defer server.Close()
	c := New(server.URL, "fixture-key", testSecret)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if e := c.Create(ctx, live.Room{SessionID: "s", Capacity: 5}); e == nil {
		t.Fatal("timeout ignored")
	}
	if e := c.Participant(context.Background(), live.Room{SessionID: "s"}, live.Member{AccountID: "a", State: "banned"}); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < cap(c.slots); i++ {
		c.slots <- struct{}{}
	}
	ctx2, stop := context.WithCancel(context.Background())
	stop()
	if _, e := c.Snapshot(ctx2, live.Room{}); e == nil {
		t.Fatal("admission ignored cancellation")
	}
	for i := 0; i < cap(c.slots); i++ {
		<-c.slots
	}
}

func TestSnapshotDistinguishesMissingAndEmptyRoom(t *testing.T) {
	for _, exists := range []bool{true, false} {
		t.Run(map[bool]string{true: "empty", false: "missing"}[exists], func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !exists {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(404)
					_, _ = w.Write([]byte(`{"code":"not_found","msg":"fixture absent"}`))
					return
				}
				w.Header().Set("Content-Type", "application/protobuf")
				w.WriteHeader(200)
			}))
			defer server.Close()
			c := New(server.URL, "fixture-key", testSecret)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			snapshot, e := c.Snapshot(ctx, live.Room{SessionID: "fixture"})
			if e != nil || snapshot.Exists != exists || len(snapshot.Participants) != 0 || snapshot.MediaContinuityVerified {
				t.Fatal("provider absence conflated with empty room", e)
			}
		})
	}
}

func TestHiddenTokenCannotPublishOrAdminister(t *testing.T) {
	c := New("https://example.invalid", "fixture-key", testSecret)
	token, e := c.Token(live.Grant{Room: live.Room{SessionID: "hidden-session", Kind: "audio"}, Member: live.Member{State: "active", Role: "audience", Seat: 1, Hidden: true}, Identity: "auditable-identity"}, time.Minute)
	if e != nil {
		t.Fatal(e)
	}
	v, e := auth.ParseAPIToken(token)
	if e != nil {
		t.Fatal(e)
	}
	_, claims, e := v.Verify(testSecret)
	if e != nil {
		t.Fatal(e)
	}
	g := claims.Video
	if g == nil || !g.Hidden || g.RoomAdmin || g.RoomCreate || g.RoomList || g.CanPublish == nil || *g.CanPublish || g.CanPublishData == nil || *g.CanPublishData || g.Room != "hidden-session" || claims.Identity != "auditable-identity" {
		t.Fatal("unsafe hidden grants")
	}
}

func TestHiddenParticipantUpdateUsesOfficialPermission(t *testing.T) {
	seen := make(chan bool, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		var body livekit.UpdateParticipantRequest
		raw, e := io.ReadAll(io.LimitReader(r.Body, 8192))
		if e == nil {
			e = proto.Unmarshal(raw, &body)
		}
		seen <- e == nil && body.Room == "controlled-session" && body.Identity == "auditable" && body.Permission != nil && body.Permission.Hidden && !body.Permission.CanPublish && !body.Permission.CanPublishData
		response, e := proto.Marshal(&livekit.ParticipantInfo{Identity: "auditable"})
		if e != nil {
			t.Error("controlled proto response")
			w.WriteHeader(500)
			return
		}
		w.Header().Set("Content-Type", "application/protobuf")
		_, _ = w.Write(response)

	}))
	defer server.Close()
	c := New(server.URL, "fixture-key", testSecret)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if e := c.Participant(ctx, live.Room{SessionID: "controlled-session", Kind: "audio"}, live.Member{AccountID: "auditable", State: "active", Role: "audience", Seat: 1, Hidden: true}); e != nil {
		t.Fatal(e)
	}
	select {
	case valid := <-seen:
		if !valid {
			t.Fatal("hidden permission not transmitted safely")
		}
	case <-ctx.Done():
		t.Fatal("provider request absent")
	}
}

func TestExpiredTokenAndSignedTrackEvidence(t *testing.T) {
	c := New("https://provider.invalid", "fixture-key", testSecret)
	token, e := c.Token(live.Grant{Room: live.Room{SessionID: "immutable"}, Member: live.Member{State: "active"}, Identity: "account"}, time.Minute)
	if e != nil {
		t.Fatal(e)
	}
	parts := strings.Split(token, ".")
	payload, e := base64.RawURLEncoding.DecodeString(parts[1])
	if e != nil {
		t.Fatal(e)
	}
	var claims map[string]any
	if e := json.Unmarshal(payload, &claims); e != nil {
		t.Fatal(e)
	}
	claims["exp"] = time.Now().Add(-2 * time.Minute).Unix()
	claims["nbf"] = time.Now().Add(-3 * time.Minute).Unix()
	payload, e = json.Marshal(claims)
	if e != nil {
		t.Fatal(e)
	}
	parts[1] = base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, []byte(testSecret))
	_, _ = mac.Write([]byte(parts[0] + "." + parts[1]))
	parts[2] = base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	verifier, e := auth.ParseAPIToken(strings.Join(parts, "."))
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e := verifier.Verify(testSecret); e == nil {
		t.Fatal("expired token verified")
	}
	body := []byte(`{"event":"track_published","id":"track-event","createdAt":"1795560000","room":{"name":"session","sid":"RM_1"},"participant":{"identity":"account","sid":"PA_1"},"track":{"sid":"TR_mic","source":"MICROPHONE","muted":true}}`)
	v, e := c.Verify(signed(t, body))
	if e != nil || v.Track.ID != "TR_mic" || v.Track.Source != "microphone" || !v.Track.Muted {
		t.Fatal("track evidence lost", v, e)
	}
}

func TestPrivateCallTokenRestrictions(t *testing.T) {
	c := New("https://provider.invalid", "fixture-key", testSecret)
	for _, kind := range []string{"audio", "video"} {
		token, e := c.Token(live.Grant{Room: live.Room{SessionID: "pc_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Kind: kind, Capacity: 2, Visibility: "private"}, Member: live.Member{State: "active", Role: "host"}, Identity: "opaque-participant"}, 30*time.Second)
		if e != nil {
			t.Fatal(e)
		}
		verifier, e := auth.ParseAPIToken(token)
		if e != nil {
			t.Fatal(e)
		}
		_, claims, e := verifier.Verify(testSecret)
		if e != nil {
			t.Fatal(e)
		}
		g := claims.Video
		if claims.Identity != "opaque-participant" || g.Room != "pc_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" || !g.RoomJoin || !g.GetCanPublish() || !g.GetCanSubscribe() || g.GetCanPublishData() || g.RoomAdmin || g.RoomCreate || g.RoomList || g.RoomRecord || g.Hidden || g.Recorder || g.Agent || g.IngressAdmin || g.CanUpdateOwnMetadata == nil || *g.CanUpdateOwnMetadata || g.CanSubscribeMetrics == nil || *g.CanSubscribeMetrics {
			t.Fatal("unsafe private grants")
		}
		want := 1
		if kind == "video" {
			want = 2
		}
		if len(g.CanPublishSources) != want || g.CanPublishSources[0] != "microphone" || want == 2 && g.CanPublishSources[1] != "camera" {
			t.Fatal("unsafe private sources")
		}
		parts := strings.Split(token, ".")
		b, _ := base64.RawURLEncoding.DecodeString(parts[1])
		var dates map[string]any
		if json.Unmarshal(b, &dates) != nil || dates["exp"].(float64)-dates["nbf"].(float64) > 30 {
			t.Fatal("token expiry")
		}
	}
	body := []byte(`{"event":"participant_joined","id":"private-event","createdAt":"1795560000","room":{"name":"pc_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","sid":"RM_private"},"participant":{"identity":"opaque","sid":"PA_private","state":"ACTIVE","kind":"STANDARD"}}`)
	v, e := c.Verify(signed(t, body))
	if e != nil || v.ConnectionState != "active" || v.ParticipantKind != "standard" {
		t.Fatal("verified evidence missing", e)
	}
}

func TestPrivateRoomCapacityAndSnapshotEvidence(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var response proto.Message
		switch {
		case strings.HasSuffix(r.URL.Path, "CreateRoom"):
			var v livekit.CreateRoomRequest
			b, e := io.ReadAll(io.LimitReader(r.Body, 8192))
			if e != nil || proto.Unmarshal(b, &v) != nil || v.Name != "pc_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" || v.MaxParticipants != 2 || v.EmptyTimeout != 30 || v.DepartureTimeout != 30 {
				t.Error("private room isolation/capacity")
			}
			response = &livekit.Room{Sid: "RM_private", Name: v.Name, MaxParticipants: 2}
		case strings.HasSuffix(r.URL.Path, "ListRooms"):
			response = &livekit.ListRoomsResponse{Rooms: []*livekit.Room{{Sid: "RM_private", Name: "pc_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", MaxParticipants: 2}}}
		case strings.HasSuffix(r.URL.Path, "ListParticipants"):
			response = &livekit.ListParticipantsResponse{Participants: []*livekit.ParticipantInfo{{Sid: "PA_private", Identity: "opaque", State: livekit.ParticipantInfo_ACTIVE, Kind: livekit.ParticipantInfo_STANDARD}}}
		default:
			t.Error("unexpected provider operation")
			w.WriteHeader(500)
			return
		}
		b, e := proto.Marshal(response)
		if e != nil {
			t.Error(e)
			return
		}
		w.Header().Set("Content-Type", "application/protobuf")
		_, _ = w.Write(b)
	}))
	defer server.Close()
	c := New(server.URL, "fixture-key", testSecret)
	r := live.Room{SessionID: "pc_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Capacity: 999, Kind: "audio"}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if e := c.Create(ctx, r); e != nil {
		t.Fatal(e)
	}
	v, e := c.Snapshot(ctx, r)
	if e != nil || !v.Exists || v.RoomSID != "RM_private" || v.Capacity != 2 || len(v.Participants) != 1 || v.Participants[0].ConnectionState != "active" || v.Participants[0].Kind != "standard" || v.MediaContinuityVerified {
		t.Fatal("trusted private snapshot", e)
	}
}
