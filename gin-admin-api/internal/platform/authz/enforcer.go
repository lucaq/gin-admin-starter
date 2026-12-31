package authz

import (
	"context"
	_ "embed"
	"fmt"
	"sync"
	"time"

	"github.com/casbin/casbin/v3"
	"github.com/casbin/casbin/v3/model"
	"gorm.io/gorm"
)

//go:embed model.conf
var modelText string

type Enforcer struct {
	inner      *casbin.SyncedEnforcer
	mu         sync.RWMutex
	ready      bool
	revision   uint64
	syncPolicy func(context.Context) error
}

func New(database *gorm.DB) (*Enforcer, error) {
	if database == nil {
		return nil, fmt.Errorf("database is required")
	}
	return NewMemory()
}

// Bind installs the read-only loader before serving requests.
func (e *Enforcer) Bind(loader func(context.Context) error) { e.syncPolicy = loader }
func (e *Enforcer) Sync(ctx context.Context) error {
	if e == nil {
		return fmt.Errorf("missing enforcer")
	}
	if e.syncPolicy != nil {
		return e.syncPolicy(ctx)
	}
	if !e.Ready() {
		return fmt.Errorf("authorization unavailable")
	}
	return nil
}

func (e *Enforcer) Monitor(ctx context.Context) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			probe, cancel := context.WithTimeout(ctx, 3*time.Second)
			_ = e.Sync(probe)
			cancel()
		}
	}
}

type versionKey struct{}

func WithRevision(ctx context.Context, rev uint64) context.Context {
	return context.WithValue(ctx, versionKey{}, rev)
}
func Revision(ctx context.Context) uint64 { v, _ := ctx.Value(versionKey{}).(uint64); return v }
func (e *Enforcer) Revision() uint64      { e.mu.RLock(); defer e.mu.RUnlock(); return e.revision }

// Install swaps a complete candidate and its verified revision in one critical section.
func (e *Enforcer) Install(candidate *Enforcer, rev uint64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if candidate.inner == nil || rev == 0 || rev < e.revision {
		return fmt.Errorf("invalid policy revision")
	}
	e.inner, e.revision, e.ready = candidate.inner, rev, true
	return nil
}

func NewMemory() (*Enforcer, error) {
	casbinModel, err := model.NewModelFromString(modelText)
	if err != nil {
		return nil, err
	}
	inner, err := casbin.NewSyncedEnforcer(casbinModel)
	if err != nil {
		return nil, err
	}
	return &Enforcer{inner: inner}, nil
}

func (e *Enforcer) Enforce(ctx context.Context, subject, permission string) (bool, error) {
	if e == nil {
		return false, fmt.Errorf("authorization enforcer is not configured")
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.inner == nil {
		return false, fmt.Errorf("authorization enforcer is not configured")
	}
	if !e.ready || (Revision(ctx) != 0 && Revision(ctx) != e.revision) {
		return false, fmt.Errorf("authorization projection is not ready")
	}
	return e.inner.Enforce(subject, permission)
}

// Ready is local health only. Each protected request calls Sync first.
func (e *Enforcer) Ready() bool {
	if e == nil {
		return false
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.inner != nil && e.ready
}

// MarkUnready makes every authorization check fail closed. Rebuild callers
// must do this before reading a new snapshot so stale policy is never used
// while the source of truth and its projections may differ.
func (e *Enforcer) MarkUnready() {
	if e == nil {
		return
	}
	e.mu.Lock()
	e.ready = false
	e.mu.Unlock()
}

// MarkReady publishes that both the in-memory and persistence projections are
// synchronized. It must only be called after the complete rebuild succeeds.
func (e *Enforcer) MarkReady() error {
	if e == nil {
		return fmt.Errorf("authorization enforcer is not configured")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.inner == nil {
		return fmt.Errorf("authorization enforcer is not configured")
	}
	e.ready = true
	return nil
}

// ReplaceProjection rebuilds Casbin from the authoritative role assignments
// and role permissions stored in the system tables. Casbin remains a projection,
// never the source of truth.
func (e *Enforcer) ReplaceProjection(rolePermissions, userRoles [][]string) error {
	if e == nil {
		return fmt.Errorf("authorization enforcer is not configured")
	}
	e.mu.RLock()
	configured := e.inner != nil
	e.mu.RUnlock()
	if !configured {
		return fmt.Errorf("authorization enforcer is not configured")
	}
	// Build a complete replacement before taking the write lock. This keeps the
	// active policy available during rebuild and prevents readers from observing
	// a temporarily empty or partially populated projection.
	modelCopy, err := model.NewModelFromString(modelText)
	if err != nil {
		return fmt.Errorf("parse Casbin model: %w", err)
	}
	replacement, err := casbin.NewSyncedEnforcer(modelCopy)
	if err != nil {
		return fmt.Errorf("create replacement Casbin enforcer: %w", err)
	}
	replacement.EnableAutoSave(false)
	if len(rolePermissions) > 0 {
		if _, err := replacement.AddPolicies(rolePermissions); err != nil {
			return fmt.Errorf("add role permissions: %w", err)
		}
	}
	if len(userRoles) > 0 {
		if _, err := replacement.AddGroupingPolicies(userRoles); err != nil {
			return fmt.Errorf("add user roles: %w", err)
		}
	}
	e.mu.Lock()
	e.inner = replacement
	e.mu.Unlock()
	return nil
}
