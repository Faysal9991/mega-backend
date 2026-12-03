package httpapi

import (
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/response"
	"github.com/go-chi/chi/v5"
	"net/http"
	"net/url"
	"strconv"
)

func (h *Handler) commentCommand(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		in := live.CommentCommand{Kind: kind, RoomID: chi.URLParam(r, "id"), Target: chi.URLParam(r, "target")}
		keys := r.Header.Values("Idempotency-Key")
		var e error
		if len(keys) != 1 || r.URL.RawQuery != "" {
			e = live.Fail(apperror.ValidationFailed)
		} else {
			in.Key = keys[0]
			switch kind {
			case "comment.created":
				var b struct {
					Session string `json:"session_id"`
					Text    string `json:"text"`
				}
				e = h.strict.Decode(r, &b)
				in.SessionID, in.Text = b.Session, b.Text
			case "comment.deleted":
				var b struct {
					Session string `json:"session_id"`
					Reason  string `json:"reason"`
				}
				e = h.strict.Decode(r, &b)
				in.SessionID, in.Reason = b.Session, b.Reason
			default:
				var b struct {
					Session string `json:"session_id"`
					Muted   *bool  `json:"muted"`
					Reason  string `json:"reason"`
				}
				e = h.strict.Decode(r, &b)
				in.SessionID, in.Reason = b.Session, b.Reason
				if e == nil && b.Muted == nil {
					e = live.Fail(apperror.ValidationFailed)
				}
				if b.Muted != nil {
					in.Muted = *b.Muted
					if !*b.Muted {
						in.Kind = "comment.unmuted"
					}
				}
			}
		}
		var out live.CommentEvent
		if e == nil {
			e = in.Validate()
		}
		if e == nil {
			service, ok := h.service.(live.CommentStore)
			if !ok {
				e = live.Fail(apperror.ServiceUnavailable)
			} else {
				out, e = service.CommentCommand(r.Context(), credentials(r), in)
			}
		}
		h.write(w, r, 202, "LIVE_COMMAND_ACCEPTED", out, e, response.Options{})
	}
}
func (h *Handler) commentHistory(w http.ResponseWriter, r *http.Request) {
	values, parseErr := url.ParseQuery(r.URL.RawQuery)
	limit := 20
	session, cursor := values.Get("session_id"), values.Get("cursor")
	var e error
	if parseErr != nil {
		e = live.Fail(apperror.ValidationFailed)
	}
	for k, v := range values {
		if len(v) != 1 || v[0] == "" || (k != "session_id" && k != "cursor" && k != "limit") {
			e = live.Fail(apperror.ValidationFailed)
		}
	}
	if raw := values.Get("limit"); raw != "" {
		var err error
		limit, err = strconv.Atoi(raw)
		if err != nil {
			e = live.Fail(apperror.ValidationFailed)
		}
	}
	var out live.CommentPage
	if e == nil {
		_, e = live.CommentHistoryCursor(chi.URLParam(r, "id"), session, cursor, limit)
	}
	if e == nil {
		service, ok := h.service.(live.CommentStore)
		if !ok {
			e = live.Fail(apperror.ServiceUnavailable)
		} else {
			out, e = service.CommentHistory(r.Context(), credentials(r), chi.URLParam(r, "id"), session, cursor, limit)
		}
	}
	var next *string
	if out.More {
		next = &out.Next
	}
	h.write(w, r, 200, "LIVE_RESOURCE_FETCHED", out.Events, e, response.Options{Meta: &response.Meta{Pagination: response.Pagination{Limit: limit, NextCursor: next, HasMore: out.More}}})
}
