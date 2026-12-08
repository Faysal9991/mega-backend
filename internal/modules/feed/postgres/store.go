package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	accesspg "github.com/Faysal9991/mega-backend/internal/modules/access/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/feed"
	"github.com/Faysal9991/mega-backend/internal/modules/feed/postgres/feedsql"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	identitypg "github.com/Faysal9991/mega-backend/internal/modules/identity/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/identity/postgres/identitysql"
	socialpg "github.com/Faysal9991/mega-backend/internal/modules/social/postgres"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/requestmeta"
	"github.com/jackc/pgx/v5"

	"github.com/jackc/pgx/v5/pgxpool"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Store struct {
	pool     *pgxpool.Pool
	guard    *socialpg.Store
	identity *identitypg.Repository
	staff    *accesspg.Repository
	budget   time.Duration
}

func New(p *pgxpool.Pool, budget time.Duration) (*Store, error) {
	g, e := socialpg.New(p, budget)
	if e != nil {
		return nil, e
	}
	i, e := identitypg.New(p)
	if e != nil {
		return nil, e
	}
	a, e := accesspg.New(p)
	if e != nil {
		return nil, e
	}
	return &Store{p, g, i, a, budget}, nil
}
func safe(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return feed.Fail(apperror.NotFound)
	}
	return access.Safe(e)
}
func (s *Store) Ready(ctx context.Context) error {
	ok, e := feedsql.New(s.pool).Ready(ctx)
	if e != nil || !ok {
		return feed.Fail(apperror.ServiceUnavailable)
	}
	return nil
}
func (s *Store) within(ctx context.Context, c access.Credentials, id string, extra []string, fn func(context.Context, pgx.Tx, *feedsql.Queries, string) error) error {
	if id != "" && !access.ValidID(id) {
		return feed.Fail(apperror.ValidationFailed)
	}
	ctx, cancel := context.WithTimeout(ctx, s.budget)
	defer cancel()
	targets := append([]string{}, extra...)
	if len(c.Access) != 43 || !identity.ValidInstallation(c.Installation) {
		return feed.Fail(apperror.Unauthenticated)
	}
	_, e := s.identity.Access(ctx, identity.Digest(c.Access), c.Installation)
	if errors.Is(e, identity.ErrMissing) {
		return feed.Fail(apperror.Unauthenticated)
	}
	if e != nil {
		return safe(e)
	}
	if id != "" {
		v, e := feedsql.New(s.pool).Discover(ctx, id)
		if e != nil {
			return safe(e)
		}
		targets = append(targets, v.AuthorID)
		if v.OriginalAuthor != "" {
			targets = append(targets, v.OriginalAuthor)
		}
	}
	slices.Sort(targets)
	targets = slices.Compact(targets)
	return safe(s.guard.AuthorizedTargets(ctx, c, targets, func(ctx context.Context, tx pgx.Tx, actor string) error { return fn(ctx, tx, feedsql.New(tx), actor) }))
}
func visible(ctx context.Context, q *feedsql.Queries, actor, id string) error {
	ok, e := q.Visible(ctx, feedsql.VisibleParams{Viewer: actor, Post: id})
	if e != nil {
		return e
	}
	if !ok {
		return feed.Fail(apperror.NotFound)
	}
	return nil
}
func lock(ctx context.Context, q *feedsql.Queries, id string) (feedsql.AppFeedPost, error) {
	d, e := q.Discover(ctx, id)
	if e != nil {
		return feedsql.AppFeedPost{}, e
	}
	root, e := q.Post(ctx, d.RootID)
	if e != nil {
		return root, e
	}
	if d.RootID == id {
		return root, nil
	}
	return q.Post(ctx, id)
}
func notify(ctx context.Context, q *feedsql.Queries, recipient, actor, post, kind, comment, emoji, mention, event string) error {
	if recipient == actor {
		return nil
	}
	p, e := json.Marshal(map[string]string{"post_id": post, "actor_id": actor, "event_type": kind, "comment_id": comment, "emoji": emoji, "mention_id": mention, "event_id": event})
	if e != nil {
		return e
	}
	return q.Notification(ctx, feedsql.NotificationParams{ID: access.ID(), AccountID: recipient, Reference: event, Payload: string(p)})
}
func mentions(ctx context.Context, q *feedsql.Queries, actor, post, comment string, targets []string, skip string) error {
	if e := q.ClearMentions(ctx, feedsql.ClearMentionsParams{PostID: post, CommentID: comment, Targets: targets}); e != nil {
		return e
	}
	for _, target := range targets {
		if target == actor {
			continue
		}
		ref, e := q.Mention(ctx, feedsql.MentionParams{ID: access.ID(), PostID: post, CommentID: comment, TargetID: target, ActorID: actor})
		if errors.Is(e, pgx.ErrNoRows) {
			continue
		}
		if e != nil {
			return e
		}
		if target == skip {
			continue
		}
		if e = notify(ctx, q, target, actor, post, "mention", comment, "", ref, ref); e != nil {
			return e
		}
	}
	return nil
}
func images(ctx context.Context, q *feedsql.Queries, actor, post string, ids []string) error {
	rows, e := q.Assets(ctx, feedsql.AssetsParams{OwnerID: actor, Ids: ids})
	if e != nil {
		return e
	}
	if len(rows) != len(ids) {
		return feed.Fail(apperror.ValidationFailed)
	}
	if e = q.ClearImages(ctx, post); e != nil {
		return e
	}
	for i, id := range ids {
		if e = q.AddImage(ctx, feedsql.AddImageParams{PostID: post, AssetID: id, Position: int16(i)}); e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) Command(ctx context.Context, c access.Credentials, id, key string, in feed.Command) (out feed.Result, err error) {
	ctx, cancel := context.WithTimeout(ctx, s.budget)
	defer cancel()
	if !in.Valid(id) || !access.ValidCorrelation(key) || len(key) > 64 {
		return out, feed.Fail(apperror.ValidationFailed)
	}
	targets := append([]string{}, in.Mentions...)
	if in.Comment != "" || in.Parent != "" {
		comment := in.Comment
		if comment == "" {
			comment = in.Parent
		}
		if len(c.Access) != 43 || !identity.ValidInstallation(c.Installation) {
			return out, feed.Fail(apperror.Unauthenticated)
		}
		a, e := feedsql.New(s.pool).CommentAuthor(ctx, feedsql.CommentAuthorParams{ID: comment, PostID: id})
		if e != nil {
			return out, safe(e)
		}
		targets = append(targets, a)
	}
	resource := id
	if in.Action == "share" {
		resource = in.Original
	}
	b, e := json.Marshal(struct {
		ID      string
		Command feed.Command
	}{id, in})
	if e != nil {
		return out, safe(e)
	}
	fp := identity.Digest(string(b))
	err = s.within(ctx, c, resource, targets, func(ctx context.Context, tx pgx.Tx, q *feedsql.Queries, actor string) error {
		old, e := q.Command(ctx, feedsql.CommandParams{ActorID: actor, Key: key})
		if e == nil {
			if old.Fingerprint != fp {
				return feed.Fail(apperror.Conflict)
			}
			if in.Action != "hide" && in.Action != "unhide" && in.Action != "delete" && in.Action != "delete_comment" {
				if e = visible(ctx, q, actor, old.PostID); e != nil {
					return e
				}
			}
			return json.Unmarshal(old.Result, &out)
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		n, e := identitysql.New(tx).Rate(ctx, identity.Digest("feed-write:"+actor))
		if e != nil {
			return e
		}
		if n > 60 {
			return feed.Fail(apperror.RateLimited)
		}
		var p feedsql.AppFeedPost
		if resource != "" {
			p, e = lock(ctx, q, resource)
			if e != nil {
				return e
			}
		}
		// Safety self-removal and hide controls do not disclose protected content.
		if in.Action != "create" && in.Action != "delete" && in.Action != "delete_comment" && in.Action != "unhide" && in.Action != "hide" {
			if e = visible(ctx, q, actor, resource); e != nil {
				return e
			}
		}
		switch in.Action {
		case "create", "share":
			original := ""
			if in.Action == "share" {
				if p.OriginalID.Valid {
					return feed.Fail(apperror.Conflict)
				}
				original = p.ID
			}
			p, e = q.AddPost(ctx, feedsql.AddPostParams{ID: access.ID(), AuthorID: actor, Body: in.Text, Visibility: in.Visibility, Original: original})
			if e != nil {
				return e
			}
			if e = images(ctx, q, actor, p.ID, in.Images); e != nil {
				return e
			}
			if e = mentions(ctx, q, actor, p.ID, "", in.Mentions, ""); e != nil {
				return e
			}
		case "edit":
			if p.AuthorID != actor {
				return feed.Fail(apperror.Forbidden)
			}
			if p.Deleted || p.Revision != in.Revision {
				return feed.Fail(apperror.Conflict)
			}
			if p.OriginalID.Valid && len(in.Images) > 0 || !p.OriginalID.Valid && strings.TrimSpace(in.Text) == "" && len(in.Images) == 0 {
				return feed.Fail(apperror.ValidationFailed)
			}
			if e = q.SaveEdit(ctx, p.ID); e != nil {
				return e
			}
			if e = images(ctx, q, actor, p.ID, in.Images); e != nil {
				return e
			}
			p, e = q.Edit(ctx, feedsql.EditParams{ID: p.ID, Body: in.Text, Visibility: in.Visibility})
			if e != nil {
				return e
			}
			if e = mentions(ctx, q, actor, p.ID, "", in.Mentions, ""); e != nil {
				return e
			}
		case "delete":
			if p.AuthorID != actor {
				return feed.Fail(apperror.Forbidden)
			}
			if !p.Deleted {
				if e = q.SaveEdit(ctx, p.ID); e != nil {
					return e
				}
				if e = q.ClearImages(ctx, p.ID); e != nil {
					return e
				}
				if e = q.DeletePost(ctx, p.ID); e != nil {
					return e
				}
				p.Revision++
			}
		case "react":
			if in.Emoji == "" {
				e = q.RemoveReaction(ctx, feedsql.RemoveReactionParams{PostID: p.ID, ActorID: actor})
			} else {
				event, er := q.SetReaction(ctx, feedsql.SetReactionParams{PostID: p.ID, ActorID: actor, EventID: access.ID(), Emoji: in.Emoji})
				if er != nil && !errors.Is(er, pgx.ErrNoRows) {
					return er
				}
				if er == nil {
					e = notify(ctx, q, p.AuthorID, actor, p.ID, "reaction", "", in.Emoji, "", event)
				}
			}
			if e != nil {
				return e
			}
		case "comment":
			depth := int16(0)
			if in.Parent != "" {
				parent, e := q.Comment(ctx, feedsql.CommentParams{ID: in.Parent, PostID: p.ID})
				if e != nil {
					return e
				}
				ok, e := q.CommentVisible(ctx, feedsql.CommentVisibleParams{Viewer: actor, Comment: parent.ID})
				if e != nil {
					return e
				}
				if !ok || parent.Deleted {
					return feed.Fail(apperror.NotFound)
				}
				if parent.Depth >= 2 {
					return feed.Fail(apperror.ValidationFailed)
				}
				depth = parent.Depth + 1
			}
			comment, e := q.AddComment(ctx, feedsql.AddCommentParams{ID: access.ID(), PostID: p.ID, AuthorID: actor, Parent: in.Parent, Depth: depth, Body: in.Text})
			if e != nil {
				return e
			}
			out.Comment = &comment.ID
			// A mention to the same recipient takes precedence over a duplicate comment hint.
			if e = notify(ctx, q, p.AuthorID, actor, p.ID, "comment", comment.ID, "", "", comment.ID); e != nil {
				return e
			}
			if e = mentions(ctx, q, actor, p.ID, comment.ID, in.Mentions, p.AuthorID); e != nil {
				return e
			}
		case "delete_comment":
			comment, e := q.Comment(ctx, feedsql.CommentParams{ID: in.Comment, PostID: p.ID})
			if e != nil {
				return e
			}
			if actor != comment.AuthorID && actor != p.AuthorID {
				return feed.Fail(apperror.Forbidden)
			}
			if e = q.DeleteComment(ctx, comment.ID); e != nil {
				return e
			}
			out.Comment = &comment.ID
		case "hide":
			// Existing hide is idempotent even though it removes the post from visibility.
			if e = visible(ctx, q, actor, p.ID); e != nil {
				hidden, er := q.Hidden(ctx, feedsql.HiddenParams{ActorID: actor, PostID: p.ID})
				if er != nil {
					return er
				}
				if !hidden {
					return e
				}
			}
			if e = q.Hide(ctx, feedsql.HideParams{ActorID: actor, PostID: p.ID}); e != nil {
				return e
			}
		case "unhide":
			hidden, e := q.Hidden(ctx, feedsql.HiddenParams{ActorID: actor, PostID: p.ID})
			if e != nil {
				return e
			}
			if !hidden {
				if e = visible(ctx, q, actor, p.ID); e != nil {
					return e
				}
			}
			if e = q.Unhide(ctx, feedsql.UnhideParams{ActorID: actor, PostID: p.ID}); e != nil {
				return e
			}
		case "report":
			if e = q.Report(ctx, feedsql.ReportParams{ID: access.ID(), PostID: p.ID, ActorID: actor, Reason: in.Reason}); e != nil {
				return e
			}
		}
		out.Post = p.ID
		out.Revision = p.Revision
		if in.Action == "hide" || in.Action == "unhide" {
			out.Revision = 0
		}
		out.Action = in.Action
		data, e := json.Marshal(out)
		if e != nil {
			return e
		}
		return q.SaveCommand(ctx, feedsql.SaveCommandParams{ActorID: actor, Key: key, Fingerprint: fp, PostID: p.ID, Result: string(data)})
	})
	return
}
func (s *Store) Get(ctx context.Context, c access.Credentials, id string) (out json.RawMessage, err error) {
	err = s.within(ctx, c, id, nil, func(ctx context.Context, _ pgx.Tx, q *feedsql.Queries, actor string) error {
		v, e := q.Get(ctx, feedsql.GetParams{Viewer: actor, Post: id})
		if e != nil {
			return e
		}
		if len(v) == 0 || string(v) == "null" {
			return feed.Fail(apperror.NotFound)
		}
		out = v
		return nil
	})
	return
}
func cursor(raw string, defaultValue int64) (int64, error) {
	if raw == "" {
		return defaultValue, nil
	}
	v, e := strconv.ParseInt(raw, 10, 64)
	if e != nil || v < 1 {
		return 0, feed.Fail(apperror.ValidationFailed)
	}
	return v, nil
}
func (s *Store) List(ctx context.Context, c access.Credentials, mode, profile, mark string, limit int) (out feed.Page, err error) {
	out.Items = []json.RawMessage{}
	before, e := cursor(mark, math.MaxInt64)
	if e != nil || limit < 1 || limit > 20 || !slices.Contains([]string{"public", "friends", "following", "profile"}, mode) || mode == "profile" && !access.ValidID(profile) || mode != "profile" && profile != "" {
		return out, feed.Fail(apperror.ValidationFailed)
	}
	targets := []string{}
	if profile != "" {
		targets = append(targets, profile)
	}
	err = s.within(ctx, c, "", targets, func(ctx context.Context, _ pgx.Tx, q *feedsql.Queries, a string) error {
		if profile != "" {
			ok, e := q.PairAllowed(ctx, feedsql.PairAllowedParams{Viewer: a, Peer: profile})
			if e != nil {
				return e
			}
			if !ok {
				return feed.Fail(apperror.NotFound)
			}
		}
		var v []byte
		var e error
		if mode == "profile" {
			v, e = q.ProfileList(ctx, feedsql.ProfileListParams{BeforeSeq: before, Profile: profile, Mode: mode, Actor: a, PageLimit: int32(limit)})
		} else if mode == "public" {
			v, e = q.PublicList(ctx, feedsql.PublicListParams{BeforeSeq: before, Mode: mode, Actor: a, PageLimit: int32(limit)})
		} else {
			v, e = q.List(ctx, feedsql.ListParams{BeforeSeq: before, Mode: mode, Actor: a, PageLimit: int32(limit)})
		}
		if e != nil {
			return e
		}
		return json.Unmarshal(v, &out)
	})
	return
}
func (s *Store) Comments(ctx context.Context, c access.Credentials, id, mark string, limit int) (out feed.Page, err error) {
	out.Items = []json.RawMessage{}
	after, e := cursor(mark, 0)
	if e != nil || limit < 1 || limit > 20 {
		return out, feed.Fail(apperror.ValidationFailed)
	}
	err = s.within(ctx, c, id, nil, func(ctx context.Context, _ pgx.Tx, q *feedsql.Queries, a string) error {
		if e := visible(ctx, q, a, id); e != nil {
			return e
		}
		v, e := q.Comments(ctx, feedsql.CommentsParams{PostID: id, AfterSeq: after, Actor: a, PageLimit: int32(limit)})
		if e != nil {
			return e
		}
		return json.Unmarshal(v, &out)
	})
	return
}
func (s *Store) Image(ctx context.Context, c access.Credentials, id, asset string) (out string, err error) {
	if !access.ValidID(asset) {
		return "", feed.Fail(apperror.ValidationFailed)
	}
	err = s.within(ctx, c, id, nil, func(ctx context.Context, _ pgx.Tx, q *feedsql.Queries, a string) error {
		v, e := q.Image(ctx, feedsql.ImageParams{ID: id, ID_2: asset, Actor: a})
		out = v
		return e
	})
	return
}
func (s *Store) Moderate(ctx context.Context, c access.Credentials, id, comment, key, reason string) error {
	permission := feed.PostModerate
	if comment != "" {
		permission = feed.CommentModerate
	}
	if !access.ValidID(id) || comment != "" && !access.ValidID(comment) || !access.ValidCorrelation(key) || len(key) > 64 || !access.ValidReason(reason) {
		return feed.Fail(apperror.ValidationFailed)
	}
	ctx, cancel := context.WithTimeout(ctx, s.budget)
	defer cancel()
	if e := s.staff.WithinRead(ctx, c, permission, false, "", func(access.ReadUnit) error { return nil }); e != nil {
		return safe(e)
	}
	d, e := feedsql.New(s.pool).Discover(ctx, id)
	if e != nil {
		return safe(e)
	}
	targets := []string{d.AuthorID}
	if d.OriginalAuthor != "" && d.OriginalAuthor != d.AuthorID {
		targets = append(targets, d.OriginalAuthor)
	}
	fpBytes, e := json.Marshal([]string{id, comment, reason})
	if e != nil {
		return safe(e)
	}
	fp := identity.Digest(string(fpBytes))
	return safe(s.staff.AuthorizedParticipants(ctx, c, permission, targets, func(ctx context.Context, tx pgx.Tx, u access.Unit) error {
		q := feedsql.New(tx)
		p, e := lock(ctx, q, id)
		if e != nil {
			return e
		}
		old, e := q.Command(ctx, feedsql.CommandParams{ActorID: u.Actor(), Key: key})
		if e == nil {
			if old.Fingerprint != fp {
				return feed.Fail(apperror.Conflict)
			}
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		if comment == "" {
			if !p.Deleted {
				if e = q.SaveEdit(ctx, id); e != nil {
					return e
				}
				if e = q.ClearImages(ctx, id); e != nil {
					return e
				}
				if e = q.DeletePost(ctx, id); e != nil {
					return e
				}
			}
		} else {
			if _, e = q.Comment(ctx, feedsql.CommentParams{ID: comment, PostID: id}); e != nil {
				return e
			}
			if e = q.DeleteComment(ctx, comment); e != nil {
				return e
			}
		}
		correlation := requestmeta.ID(ctx)
		if correlation == "" {
			correlation = access.ID()
		}
		if e = u.Audit(ctx, access.Audit{Actor: u.Actor(), Target: id, Action: permission, Reason: reason, Correlation: correlation, Fields: []string{"deleted"}}); e != nil {
			return e
		}
		return q.SaveCommand(ctx, feedsql.SaveCommandParams{ActorID: u.Actor(), Key: key, Fingerprint: fp, PostID: id, Result: "{}"})
	}))
}

var _ feed.API = (*Store)(nil)
