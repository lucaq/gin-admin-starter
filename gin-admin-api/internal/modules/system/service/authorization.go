package service

import (
	"context"
	"sync"

	"gin-admin-api/internal/modules/system/repository"
	"gin-admin-api/internal/platform/authz"
)

type AuthorizationService struct {
	repository AuthorizationRepository
	enforcer   *authz.Enforcer
	mutex      sync.Mutex
}

type AuthorizationRepository interface {
	AuthorizationSnapshot(context.Context) (repository.AuthorizationSnapshot, error)
	RebuildAuthorizationProjection(context.Context) error
}

func NewAuthorizationService(repo AuthorizationRepository, enforcer *authz.Enforcer) *AuthorizationService {
	return &AuthorizationService{repository: repo, enforcer: enforcer}
}

func (s *AuthorizationService) Rebuild(ctx context.Context) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	// A rebuild is a single logical publication. Any failure, including writing
	// the inspectable Casbin table after the in-memory swap, leaves the system
	// globally fail-closed until a later full rebuild succeeds.
	s.enforcer.MarkUnready()
	snapshot, err := s.repository.AuthorizationSnapshot(ctx)
	if err != nil {
		return err
	}
	if err := s.enforcer.ReplaceProjection(snapshot.RolePermissions, snapshot.UserRoles); err != nil {
		return err
	}
	// casbin_rule is a rebuildable persistence projection for inspection and
	// restart recovery. The business tables above remain the only source of
	// truth, while the in-process enforcer is swapped atomically first.
	if err := s.repository.RebuildAuthorizationProjection(ctx); err != nil {
		return err
	}
	return s.enforcer.MarkReady()
}
