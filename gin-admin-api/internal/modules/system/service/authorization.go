package service

import (
	"context"
	"errors"
	"time"

	"gin-admin-api/internal/modules/system/repository"
	"gin-admin-api/internal/platform/authz"
)

type AuthorizationService struct {
	repository AuthorizationRepository
	enforcer   *authz.Enforcer
	loading    chan struct{}
}

type AuthorizationRepository interface {
	AuthorizationSnapshot(context.Context) (repository.AuthorizationSnapshot, error)
	AuthorizationRevision(context.Context) (uint64, error)
}

func NewAuthorizationService(repo AuthorizationRepository, enforcer *authz.Enforcer) *AuthorizationService {
	s := &AuthorizationService{repository: repo, enforcer: enforcer, loading: make(chan struct{}, 1)}
	enforcer.Bind(s.Rebuild)
	return s
}

func (s *AuthorizationService) Rebuild(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rev, err := s.repository.AuthorizationRevision(ctx)
	if err != nil || rev == 0 {
		s.enforcer.MarkUnready()
		return errors.New("authorization revision unavailable")
	}
	if s.enforcer.Ready() && s.enforcer.Revision() == rev {
		return nil
	}
	select {
	case s.loading <- struct{}{}:
		defer func() { <-s.loading }()
	case <-ctx.Done():
		return ctx.Err()
	}
	// Re-read after waiting. Check outside any repeatable-read transaction.
	for range 3 {
		before, err := s.repository.AuthorizationRevision(ctx)
		if err != nil || before == 0 {
			break
		}
		if s.enforcer.Ready() && before == s.enforcer.Revision() {
			return nil
		}
		s.enforcer.MarkUnready()
		snapshot, err := s.repository.AuthorizationSnapshot(ctx)
		if err != nil {
			return err
		}
		next, err := authz.NewMemory()
		if err != nil {
			return err
		}
		if err = next.ReplaceProjection(snapshot.RolePermissions, snapshot.UserRoles); err != nil {
			return err
		}
		after, err := s.repository.AuthorizationRevision(ctx)
		if err != nil {
			return err
		}
		if before == after {
			return s.enforcer.Install(next, before)
		}
	}
	s.enforcer.MarkUnready()
	return errors.New("authorization revision unavailable or unstable")
}
