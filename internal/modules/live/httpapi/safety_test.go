package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoomLockDTOAndMediaPolicyValidation(t *testing.T) {
	id := strings.Repeat("a", 32)
	for _, kind := range []string{"lock", "unlock"} {
		for _, body := range []string{`{"reason":"Owner lock decision"}`, `{"reason":"x","locked":true}`, `{"reason":null}`, `{"reason":"x","agency_host":false}`} {
			s := &fakeService{}
			h := setup(t, s, nil)
			r := httptest.NewRequest("POST", "/rooms/"+id+"/"+kind, strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Idempotency-Key", "fixture")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			good := body == `{"reason":"Owner lock decision"}`
			if good && (w.Code != 200 || s.last.Kind != "room."+kind) || !good && (w.Code < 400 || s.called != 0) {
				t.Fatal(w.Code, w.Body.String())
			}
		}
	}
	base := `{"previous_policy_id":"","capacity":10,"seats":3,"compatibility":{"audio_host_audio":true,"audio_host_video":false,"video_host_audio":false,"video_host_video":true},"reason":"Reviewed policy","safety":`
	good := `{"lock":{"ordinary_owner":true,"agency_host":false,"global_moderator":true,"agency_grant_bypass":false},"audio":{"required":true,"grace_seconds":30,"action":"warn"},"video":{"required":true,"grace_seconds":0,"action":"remove_participant"}}`
	for _, value := range []string{good, `null`, `{}`, strings.Replace(good, `"required":true,`, "", 1), strings.Replace(good, `"grace_seconds":30`, `"grace_seconds":301`, 1), strings.Replace(good, `"warn"`, `"mute"`, 1), strings.Replace(good, `"agency_host":false`, `"agency_host":null`, 1)} {
		s := &fakeService{}
		h := setup(t, s, nil)
		r := httptest.NewRequest("POST", "/admin/live-policies", strings.NewReader(base+value+"}"))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if value == good {
			if w.Code != 200 || s.last.Policy.Safety == nil {
				t.Fatal(w.Body.String())
			}
		} else if w.Code < 400 || s.called != 0 {
			t.Fatal("policy validation bypass", value)
		}
	}
}
