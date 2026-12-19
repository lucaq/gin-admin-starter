package service

import (
	"context"
	"errors"
	"testing"

	"gin-admin-api/internal/modules/system/repository"
	"gin-admin-api/internal/platform/authz"
)

type authorizationRepositoryStub struct {
	snapshotErr error
	persistErr  error
}

func (s *authorizationRepositoryStub) AuthorizationSnapshot(context.Context) (repository.AuthorizationSnapshot, error) {
	if s.snapshotErr != nil {
		return repository.AuthorizationSnapshot{}, s.snapshotErr
	}
	return repository.AuthorizationSnapshot{
		RolePermissions: [][]string{{"role:operator", "user:list"}},
		UserRoles:       [][]string{{"user:42", "role:operator"}},
	}, nil
}

func (s *authorizationRepositoryStub) RebuildAuthorizationProjection(context.Context) error {
	return s.persistErr
}

func TestAuthorizationRebuildFailsClosedUntilCompleteSuccess(t *testing.T) {
	enforcer, err := authz.NewMemory()
	if err != nil {
		t.Fatal(err)
	}
	repo := &authorizationRepositoryStub{}
	service := NewAuthorizationService(repo, enforcer)
	ctx := context.Background()

	if err := service.Rebuild(ctx); err != nil {
		t.Fatalf("initial Rebuild() error = %v", err)
	}
	if allowed, err := enforcer.Enforce(ctx, "user:42", "user:list"); err != nil || !allowed {
		t.Fatalf("initial Enforce() = %v, %v", allowed, err)
	}

	repo.persistErr = errors.New("casbin persistence unavailable")
	if err := service.Rebuild(ctx); err == nil {
		t.Fatal("Rebuild() unexpectedly succeeded")
	}
	if enforcer.Ready() {
		t.Fatal("enforcer remained ready after persistence rebuild failed")
	}
	if allowed, err := enforcer.Enforce(ctx, "user:42", "user:list"); err == nil || allowed {
		t.Fatalf("failed rebuild Enforce() = %v, %v; want fail closed", allowed, err)
	}

	repo.persistErr = nil
	if err := service.Rebuild(ctx); err != nil {
		t.Fatalf("recovery Rebuild() error = %v", err)
	}
	if allowed, err := enforcer.Enforce(ctx, "user:42", "user:list"); err != nil || !allowed {
		t.Fatalf("recovered Enforce() = %v, %v", allowed, err)
	}
}

func TestAuthorizationSnapshotFailureMarksProjectionUnready(t *testing.T) {
	enforcer, err := authz.NewMemory()
	if err != nil {
		t.Fatal(err)
	}
	repo := &authorizationRepositoryStub{}
	service := NewAuthorizationService(repo, enforcer)
	if err := service.Rebuild(context.Background()); err != nil {
		t.Fatal(err)
	}
	repo.snapshotErr = errors.New("source unavailable")
	if err := service.Rebuild(context.Background()); err == nil {
		t.Fatal("Rebuild() unexpectedly succeeded")
	}
	if enforcer.Ready() {
		t.Fatal("enforcer remained ready after snapshot failed")
	}
}
