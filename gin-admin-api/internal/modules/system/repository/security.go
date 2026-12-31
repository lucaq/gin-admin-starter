package repository

import (
	"context"
	"errors"
	"strconv"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/platform/authz"
)

var (
	ErrAuthorizationChanged     = errors.New("authorization changed")
	ErrAuthorizationUnavailable = errors.New("authorization unavailable")
	ErrActorExpired             = errors.New("actor session expired")
	ErrUserRevision             = errors.New("user edit conflict")
	ErrCommitUnknown            = errors.New("commit outcome unknown")
)

type mutationKey struct{}
type expectedKey struct{}

// Mutation belongs to a single authenticated command. Only the transaction
// owner can suppress the separate HTTP audit after a confirmed commit.
type Mutation struct {
	Log         model.OperationLog
	SessionID   string
	AuthVersion uint64
	committed   bool
	bootstrap   bool
	unknown     bool
}

func (m *Mutation) critical() bool {
	switch m.Log.ResourceType {
	case "user", "role", "permission", "department", "session":
		return true
	case "account":
		return m.Log.Action == "account:password"
	default:
		return false
	}
}
func (m *Mutation) Unknown() bool   { return m.unknown }
func (m *Mutation) Committed() bool { return m.committed }
func WithMutation(ctx context.Context, m *Mutation) context.Context {
	return context.WithValue(ctx, mutationKey{}, m)
}
func mutation(ctx context.Context) *Mutation { m, _ := ctx.Value(mutationKey{}).(*Mutation); return m }
func WithExpectedRevision(ctx context.Context, version uint64) context.Context {
	return context.WithValue(ctx, expectedKey{}, version)
}
func checkEdit(ctx context.Context, user model.User) error {
	expected, _ := ctx.Value(expectedKey{}).(uint64)
	if (expected != 0 || mutation(ctx) != nil) && expected != user.EditRevision {
		return ErrUserRevision
	}
	return nil
}
func Created(ctx context.Context, id uint64) {
	if m := mutation(ctx); m != nil {
		m.Log.ResourceID = strconv.FormatUint(id, 10)
	}
}

// LockRevision must be the first read in the transaction. All inputs to
// scope, level and grant checks are serialized by this version. A mismatch
// invalidates the entire decision, even when the actor still has a session.
func LockRevision(ctx context.Context, tx *gorm.DB, exclusive bool) error {
	var rev uint64
	lock := " FOR SHARE"
	if exclusive {
		lock = " FOR UPDATE"
	}
	if err := tx.Raw("SELECT revision FROM admin_authz_revision WHERE id=1" + lock).Scan(&rev).Error; err != nil || rev == 0 {
		return ErrAuthorizationUnavailable
	}
	if expected := authz.Revision(ctx); expected != 0 && expected != rev {
		return ErrAuthorizationChanged
	}
	return nil
}

func (r *Repository) lockActor(tx *gorm.DB, m *Mutation, target uint64) error {
	if m.Log.OperatorID == nil || m.SessionID == "" {
		return ErrActorExpired
	}
	actor := *m.Log.OperatorID
	if target != 0 && target < actor {
		if _, err := lockUser(tx, target); err != nil {
			return err
		}
	}
	u, err := lockUser(tx, actor)
	if err != nil {
		return ErrAuthorizationUnavailable
	}
	if u.Status != model.UserStatusActive || u.AuthVersion != m.AuthVersion {
		return ErrActorExpired
	}
	if target > actor {
		if _, err := lockUser(tx, target); err != nil {
			return err
		}
	}
	// Cross-kicks must acquire session locks in the same order.
	if m.Log.Action == "session:kick" && m.Log.ResourceID < m.SessionID {
		var targets []model.Session
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=?", m.Log.ResourceID).Find(&targets).Error; err != nil {
			return err
		}
	}
	var session model.Session
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND user_id=?", m.SessionID, actor).First(&session).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrActorExpired
		}
		return ErrAuthorizationUnavailable
	}
	if session.AuthVersion != u.AuthVersion || !r.SessionActive(session, time.Now().UTC()) {
		return ErrActorExpired
	}
	return nil
}

func (r *Repository) authority(ctx context.Context, fn func(*gorm.DB) error) error {
	changed := true
	return r.change(ctx, &changed, 0, fn)
}
func (r *Repository) protected(ctx context.Context, fn func(*gorm.DB) error) error {
	return r.change(ctx, nil, 0, fn)
}

func Bootstrap(ctx context.Context, db *gorm.DB, log model.OperationLog, fn func(context.Context, *gorm.DB) error) error {
	m := &Mutation{Log: log, bootstrap: true}
	ctx = WithMutation(ctx, m)
	return New(db).authority(ctx, func(tx *gorm.DB) error { return fn(ctx, tx) })
}

// A non-nil changed flag requests the exclusive barrier. The callback can
// downgrade publication after comparing current rows (e.g. a profile edit).
func (r *Repository) change(ctx context.Context, changed *bool, target uint64, fn func(*gorm.DB) error) error {
	m := mutation(ctx)
	if changed != nil && m != nil && !m.critical() {
		return ErrAuthorizationUnavailable
	}
	completed := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		persistent := tx.Dialector.Name() != "sqlite" || m != nil
		if persistent {
			if err := LockRevision(ctx, tx, changed != nil); err != nil {
				return err
			}
			if m == nil {
				return ErrAuthorizationUnavailable
			}
			if !m.bootstrap {
				if authz.Revision(ctx) == 0 {
					return ErrAuthorizationUnavailable
				}
				if err := r.lockActor(tx, m, target); err != nil {
					return err
				}
			}
		}
		if err := fn(tx); err != nil {
			return err
		}
		if persistent && changed != nil && *changed {
			if err := publish(tx); err != nil {
				return err
			}
		}
		if m != nil && m.critical() {
			m.Log.Result = "SUCCESS"
			if err := tx.Create(&m.Log).Error; err != nil {
				return err
			}
		}
		completed = true
		return nil
	})
	if completed && err != nil {
		if m != nil {
			m.unknown = true
		}
		return ErrCommitUnknown
	}
	if err == nil && m != nil && m.critical() {
		m.committed = true
	}
	return err
}
