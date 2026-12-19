package authz

import (
	"context"
	_ "embed"
	"fmt"
	"sync"

	"github.com/casbin/casbin/v3"
	"github.com/casbin/casbin/v3/model"
	"github.com/casbin/gorm-adapter/v3"
	"gorm.io/gorm"
)

//go:embed model.conf
var modelText string

type Enforcer struct {
	inner *casbin.SyncedEnforcer
	mu    sync.RWMutex
	ready bool
}

func New(database *gorm.DB) (*Enforcer, error) {
	if database == nil {
		return nil, fmt.Errorf("database is required")
	}
	gormadapter.TurnOffAutoMigrate(database)
	adapter, err := gormadapter.NewAdapterByDBUseTableName(database, "", "casbin_rule")
	if err != nil {
		return nil, fmt.Errorf("create Casbin adapter: %w", err)
	}
	casbinModel, err := model.NewModelFromString(modelText)
	if err != nil {
		return nil, fmt.Errorf("parse Casbin model: %w", err)
	}
	inner, err := casbin.NewSyncedEnforcer(casbinModel, adapter)
	if err != nil {
		return nil, fmt.Errorf("create Casbin enforcer: %w", err)
	}
	if err := inner.LoadPolicy(); err != nil {
		return nil, fmt.Errorf("load Casbin policy: %w", err)
	}
	return &Enforcer{inner: inner}, nil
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

func (e *Enforcer) Enforce(_ context.Context, subject, permission string) (bool, error) {
	if e == nil {
		return false, fmt.Errorf("authorization enforcer is not configured")
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.inner == nil {
		return false, fmt.Errorf("authorization enforcer is not configured")
	}
	if !e.ready {
		return false, fmt.Errorf("authorization projection is not ready")
	}
	return e.inner.Enforce(subject, permission)
}

// Ready reports whether the in-memory policy and its persistence projection
// were rebuilt successfully as one logical operation.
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
