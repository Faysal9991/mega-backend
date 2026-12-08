package events

import (
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"testing"
	"time"
)

func TestStateMachine(t *testing.T) {
	valid := map[string]string{"draft/edit": "draft", "published/edit": "published", "rescheduled/edit": "rescheduled", "draft/publish": "published", "published/reschedule": "rescheduled", "rescheduled/reschedule": "rescheduled", "draft/cancel": "canceled", "published/cancel": "canceled", "rescheduled/cancel": "canceled", "live/cancel": "canceled", "canceled/cancel": "canceled", "published/start": "live", "rescheduled/start": "live", "live/complete": "completed"}
	for _, state := range []string{"draft", "published", "rescheduled", "live", "canceled", "completed", "unknown"} {
		for _, action := range []string{"edit", "publish", "reschedule", "cancel", "start", "complete", "unknown"} {
			want, ok := valid[state+"/"+action]
			got, e := Next(state, action)
			if ok && (e != nil || got != want) || !ok && e == nil {
				t.Fatalf("%s/%s result%s error%v", state, action, got, e)
			}
		}
	}
}
func TestUTCAndBounds(t *testing.T) {
	bd, e := time.Parse(time.RFC3339, "2026-12-09T18:00:00+06:00")
	if e != nil {
		t.Fatal(e)
	}
	utc, e := time.Parse(time.RFC3339, "2026-12-09T12:00:00Z")
	if e != nil || !utc.Equal(bd) {
		t.Fatal("instant conversion")
	}
	now := utc.Add(-time.Hour)
	d := Details{Title: "জন্মদিন 🎵", Description: "English বাংলা 😀", Category: "birthday", Start: bd, End: bd.Add(time.Hour), RoomType: "audio", Visibility: "invite_only", Capacity: 2}
	if !d.Valid(now) {
		t.Fatal("valid Bangladesh instant")
	}
	for _, mutate := range []func(*Details){func(d *Details) { d.Start = time.Time{} }, func(d *Details) { d.Start = now }, func(d *Details) { d.End = d.Start.Add(25 * time.Hour) }, func(d *Details) { d.Visibility = "friends" }, func(d *Details) { d.Capacity = 501 }, func(d *Details) { d.Title = "\n" }, func(d *Details) { d.Category = "UPPER" }, func(d *Details) { d.RoomType = "arbitrary" }} {
		copy := d
		mutate(&copy)
		if copy.Valid(now) {
			t.Fatal("accepted invalid details")
		}
	}
	if Overlap(utc, utc.Add(time.Hour), utc.Add(time.Hour), utc.Add(2*time.Hour)) {
		t.Fatal("adjacent slots overlap")
	}
	if !Overlap(utc, utc.Add(time.Hour), utc.Add(time.Minute), utc.Add(2*time.Minute)) {
		t.Fatal("nested overlap")
	}
}
func TestCommandShape(t *testing.T) {
	id := access.ID()
	good := Command{Action: "start", Revision: 1, Room: access.ID()}
	if !good.Valid(id) {
		t.Fatal("valid start")
	}
	bad := good
	bad.Target = access.ID()
	if bad.Valid(id) {
		t.Fatal("unrelated field accepted")
	}
	bad = good
	bad.Details = &Details{}
	if bad.Valid(id) {
		t.Fatal("details accepted on start")
	}
	if (Command{Action: "rsvp", RSVP: "going", Revision: 1}).Valid(id) {
		t.Fatal("irrelevant revision")
	}
	if (Command{Action: "slot", SlotTitle: "test", SlotStart: time.Now(), Duration: 121, SlotCapacity: 1}).Valid(id) {
		t.Fatal("unbounded slot")
	}
	if (Command{Action: "create", Details: &Details{}}).Valid(id) {
		t.Fatal("create accepts event identity")
	}
}
