package live

import (
	"testing"
	"time"
)

func TestProtectedLockActorCategories(t *testing.T) {
	p := DefaultSafety().Lock
	for _, c := range []struct {
		name                      string
		own, agency, global, want bool
	}{
		{"ordinary owner", true, false, false, true}, {"other room", false, false, false, false},
		{"agency audio or video owner", true, true, false, false}, {"agency grant", true, true, true, false},
		{"global capability", false, false, true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if p.CanChange(c.own, c.agency, c.global) != c.want {
				t.Fatal("wrong lock authority")
			}
		})
	}
	p.AgencyGrantBypass = true
	if !p.CanChange(false, true, true) || p.CanChange(true, true, false) {
		t.Fatal("protected bypass scope")
	}
	p.GlobalModerator = false
	if p.CanChange(false, true, true) {
		t.Fatal("disabled category bypass")
	}
	p.AgencyHost = true
	if !p.CanChange(true, true, false) || p.CanChange(false, true, false) {
		t.Fatal("agency ownership scope")
	}
}
func TestMediaComplianceAndEvidenceBoundaries(t *testing.T) {
	tracks := []Track{{ID: "mic", Source: "microphone"}, {ID: "cam", Source: "camera", Muted: true}}
	if MediaSignature(true, "audio_host", tracks) != "mic" || MediaSignature(true, "video_host", tracks) != "" {
		t.Fatal("classification/source/mute")
	}
	if MediaSignature(false, "video_host", nil) != "presence" {
		t.Fatal("disabled camera requirement")
	}
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for _, v := range []struct {
		gap               time.Duration
		previous, current string
		want              bool
	}{
		{time.Second, "mic", "mic", true}, {MediaEvidenceWindow, "mic", "mic", true},
		{MediaEvidenceWindow + time.Nanosecond, "mic", "mic", false}, {time.Second, "mic", "", false}, {time.Second, "", "mic", false}, {time.Second, "old", "new", false}, {0, "mic", "mic", false},
	} {
		if ConfirmedWindow(now, now.Add(v.gap), v.previous, v.current) != v.want {
			t.Fatal(v)
		}
	}
	req := DefaultSafety().Audio
	if GraceExpired(now, now.Add(30*time.Second-time.Nanosecond), req) || !GraceExpired(now, now.Add(30*time.Second), req) {
		t.Fatal("grace boundary")
	}
	req.GraceSeconds = 0
	if !GraceExpired(now, now, req) || GraceExpired(time.Time{}, now, req) {
		t.Fatal("zero grace/unverified start")
	}
}
func TestSafetyPolicyValidation(t *testing.T) {
	p := DefaultSafety()
	if !p.Valid() || !(*SafetyPolicy)(nil).Effective().Valid() {
		t.Fatal("defaults")
	}
	for _, req := range []MediaRequirement{{true, -1, "warn"}, {true, 301, "warn"}, {true, 30, "mute"}} {
		bad := p
		bad.Audio = req
		if bad.Valid() {
			t.Fatal("unsupported enforcement")
		}
	}
}

func TestHistoricalEventFingerprintIsStable(t *testing.T) {
	// Match the exact pre-media event shape, so old webhook retries retain their
	// durable fingerprint after adding optional track/hidden evidence.
	at := time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)
	old := struct {
		ID, Type, SessionID, RoomSID, AccountID, ParticipantSID string
		At                                                      time.Time
	}{"event", "participant_joined", "session", "room", "account", "participant", at}
	before, e := Fingerprint(old)
	if e != nil {
		t.Fatal(e)
	}
	after, e := Fingerprint(Event{ID: old.ID, Type: old.Type, SessionID: old.SessionID, RoomSID: old.RoomSID, AccountID: old.AccountID, ParticipantSID: old.ParticipantSID, At: at})
	if e != nil || before != after {
		t.Fatal("historical webhook retry fingerprint changed", e)
	}
}

func TestRequiredMediaCannotQualifyFromSnapshotsAlone(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if QualifyingMediaWindow(true, false, at, at.Add(time.Second), "observed|mic", "observed|mic") {
		t.Fatal("snapshot-only media fabricated qualifying duration")
	}
	if !QualifyingMediaWindow(true, true, at, at.Add(time.Second), "attested|mic", "attested|mic") {
		t.Fatal("trusted continuous recovery rejected")
	}
	if QualifyingMediaWindow(true, true, at, at.Add(time.Second), "observed|mic", "attested|mic") {
		t.Fatal("unverified-to-verified gap credited")
	}
	if !QualifyingMediaWindow(false, false, at, at.Add(time.Second), "presence", "presence") {
		t.Fatal("explicitly disabled requirement rejected presence evidence")
	}
}
