// Package commentread projects committed comment events without authorization
// or writes. Callers own authentication/worker fencing and transaction lifetime.
package commentread

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	"github.com/Faysal9991/mega-backend/internal/modules/live/postgres/livesql"
	"github.com/Faysal9991/mega-backend/internal/modules/packages/postgres/packagessql"
	"strconv"
)

func Events(ctx context.Context, db livesql.DBTX, events []livesql.AppLiveCommentEvent) ([]live.CommentEvent, error) {
	if len(events) > 50 {
		return nil, errors.New("comment projection bound")
	}
	ids, accounts := []string{}, []string{}
	for _, e := range events {
		if e.CommentID.Valid {
			ids = append(ids, e.CommentID.String)
		}
		if e.Kind == "comment.created" {
			accounts = append(accounts, e.SenderID)
		}
	}
	comments, e := livesql.New(db).CommentsByIDs(ctx, ids)
	if e != nil {
		return nil, e
	}
	byID := map[string]livesql.AppLiveRoomComment{}
	for _, c := range comments {
		byID[c.ID] = c
	}
	visuals, e := packagessql.New(db).EffectiveVisualsBatch(ctx, accounts)
	if e != nil {
		return nil, e
	}
	styles := map[string][]live.CommentVisual{}
	for _, v := range visuals {
		var style live.CommentVisual
		if e = json.Unmarshal([]byte(v.Visual), &style); e != nil {
			return nil, e
		}
		switch style.Category {
		case "profile_frame", "comment_frame", "chat_bubble_frame", "badge", "bubble_color":
			styles[v.AccountID] = append(styles[v.AccountID], style)
		}
	}
	out := make([]live.CommentEvent, 0, len(events))
	for _, e := range events {
		v := live.CommentEvent{Version: 1, ID: e.ID, RoomID: e.RoomID, SessionID: e.SessionID, Sequence: strconv.FormatInt(e.Sequence, 10), Kind: e.Kind, SenderID: e.SenderID, At: e.CreatedAt.Time.UTC(), TargetID: e.TargetID, Visuals: []live.CommentVisual{}}
		if e.CommentID.Valid {
			v.CommentID = e.CommentID.String
			c, ok := byID[v.CommentID]
			if !ok || e.Kind == "comment.created" && c.Deleted {
				continue
			}
			if e.Kind == "comment.created" {
				v.Text = c.Body
				if style := styles[e.SenderID]; style != nil {
					v.Visuals = style
				}
			}
		}
		if _, err := live.EncodeCommentEvent(v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}
