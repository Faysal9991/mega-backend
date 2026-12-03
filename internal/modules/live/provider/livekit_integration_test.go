//go:build livekit_integration

package provider

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Faysal9991/mega-backend/internal/modules/delivery/providers/roomdata"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	"github.com/livekit/protocol/livekit"
	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/twitchtv/twirp"
)

// Explicit opt-in control-plane check for the owner-provided isolated service.
// Never lists other rooms or connects PostgreSQL/Redis. Credentials stay in the
// environment and are never included in logs, test names or failure text.
func TestLiveKitIsolatedControlAPI(t *testing.T) {
	const target = "https://oralivetest.maxlived.net"
	if os.Getenv("BIHO_LIVEKIT_TEST_ACK") != "oralivetest.maxlived.net" || os.Getenv("BIHO_LIVEKIT_TEST_URL") != target {
		t.Fatal("exact isolated LiveKit acknowledgment required")
	}
	key, secret := os.Getenv("BIHO_LIVEKIT_TEST_API_KEY"), os.Getenv("BIHO_LIVEKIT_TEST_API_SECRET")
	if key == "" || secret == "" {
		t.Fatal("isolated LiveKit credentials required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	fail := func(stage string, e error) {
		t.Helper()
		if e != nil {
			var wire twirp.Error
			code := "transport"
			if errors.As(e, &wire) {
				code = string(wire.Code())
			}
			if errors.Is(e, context.DeadlineExceeded) {
				code = "deadline"
			}
			t.Fatalf("%s failed (%s); provider details redacted", stage, code)
		}
	}
	var raw [16]byte
	if _, e := rand.Read(raw[:]); e != nil {
		t.Fatal("fixture identity unavailable")
	}
	id := hex.EncodeToString(raw[:])
	var sessionRaw [16]byte
	if _, e := rand.Read(sessionRaw[:]); e != nil {
		t.Fatal("fixture session unavailable")
	}
	room := live.Room{ID: id, SessionID: hex.EncodeToString(sessionRaw[:]), Kind: "audio", Capacity: 2}
	api := lksdk.NewRoomServiceClient(target, key, secret)
	client := New(target, key, secret)
	exists := func(ctx context.Context) (bool, error) {
		v, e := api.ListRooms(ctx, &livekit.ListRoomsRequest{Names: []string{room.SessionID}})
		if e != nil {
			return false, e
		}
		return len(v.Rooms) != 0, nil
	}
	before, e := exists(ctx)
	fail("exact-room preflight", e)
	if before {
		t.Fatal("synthetic name collision; no mutation")
	}
	// Register cleanup before create, including a create whose reply is lost.
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 20*time.Second)
		defer done()
		if e := client.Close(clean, room); e != nil {
			t.Error("synthetic room cleanup failed; provider details redacted")
			return
		}
		present, e := exists(clean)
		if e != nil || present {
			t.Error("synthetic room absence not verified")
			return
		}
		t.Log("PASS exact synthetic room deletion verified; no other room targeted")
	}()
	fail("backend adapter create", client.Create(ctx, room))
	created, e := api.ListRooms(ctx, &livekit.ListRoomsRequest{Names: []string{room.SessionID}})
	fail("exact-room readback", e)
	if len(created.Rooms) != 1 || created.Rooms[0].Name != room.SessionID || created.Rooms[0].MaxParticipants != 2 {
		t.Fatal("synthetic room metadata mismatch")
	}
	var metadata struct {
		RoomID string `json:"room_id"`
		Kind   string `json:"room_type"`
	}
	if json.Unmarshal([]byte(created.Rooms[0].Metadata), &metadata) != nil || metadata.RoomID != id || metadata.Kind != "audio" {
		t.Fatal("backend adapter room metadata mismatch")
	}
	snapshot, e := client.Snapshot(ctx, room)
	fail("backend adapter snapshot", e)
	if !snapshot.Exists || len(snapshot.Participants) != 0 || snapshot.MediaContinuityVerified {
		t.Fatal("empty snapshot or fail-closed continuity mismatch")
	}
	payload, e := json.Marshal(live.CommentEvent{Version: 1, ID: id, RoomID: id, SessionID: room.SessionID, Sequence: "1", Kind: "comment.created", SenderID: id, At: time.Now().UTC(), CommentID: id, Text: "Synthetic বাংলা 🙂", Visuals: []live.CommentVisual{}})
	fail("comment encoding", e)
	fail("reliable comment SendData acceptance", roomdata.NewLiveKit(target, key, secret).SendComment(ctx, room.SessionID, payload))
	fail("backend adapter close", client.Close(ctx, room))
	fail("idempotent close", client.Close(ctx, room))
	present, e := exists(ctx)
	fail("postclose readback", e)
	if present {
		t.Fatal("synthetic room retained")
	}
	t.Log("PASS authenticated backend adapter create/readback/empty snapshot/reliable comment SendData/close/idempotent close; snapshot does not attest media continuity; WebRTC tracks and trusted collector NOT TESTED")
}
