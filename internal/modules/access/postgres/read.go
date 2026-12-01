package postgres

import (
	"context"
	"slices"

	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/profiles"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
)

// readView deliberately does not embed Unit or expose a transaction. Consumers
// cannot assert it to Unit, write audit, or upgrade the advisory lock.
type readView struct{ u *unit }

func (v readView) Actor() string { return v.u.Actor() }
func (v readView) Effective() access.Effective {
	e := v.u.Effective()
	e.Permissions = slices.Clone(e.Permissions)
	e.Denied = slices.Clone(e.Denied)
	return e
}
func (v readView) Profile(c context.Context, id string) (profiles.Profile, error) {
	return v.u.Profile(c, id)
}
func (v readView) User(c context.Context, id string) (access.User, error) { return v.u.User(c, id) }
func (v readView) Private(c context.Context, id string) (access.Private, error) {
	return v.u.Private(c, id)
}
func (v readView) Directory(c context.Context, cursor string, n int) ([]access.User, error) {
	return v.u.Directory(c, cursor, n)
}
func (v readView) Roles(c context.Context) ([]access.Role, error) { return v.u.Roles(c) }
func (v readView) Assignments(c context.Context, id string) ([]string, error) {
	return v.u.Assignments(c, id)
}

// WithinRead opts proven data-read-only use cases into the shared gate. Rate
// accounting still occurs in its separate preflight transaction. Installation
// and account SHARE row locks keep Identity's independent writers synchronized.
func (r *Repository) WithinRead(ctx context.Context, c access.Credentials, permission string, owner bool, target string, fn func(access.ReadUnit) error) error {
	if fn == nil {
		return access.Failure(apperror.ServiceUnavailable)
	}
	return r.read(ctx, c, permission, owner, target, func(u *unit) error { return fn(readView{u}) })
}
func (r *Repository) read(ctx context.Context, c access.Credentials, permission string, owner bool, target string, fn func(*unit) error) error {
	return r.within(ctx, c, permission, owner, target, true, func(u access.Unit) error { return fn(u.(*unit)) })
}
