package service

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"gin-admin-api/internal/modules/system/repository"
	"gin-admin-api/internal/platform/authz"
)

type authorizationRepositoryStub struct {
	snapshotErr error
	persistErr  error
	revision    uint64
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

func (s *authorizationRepositoryStub) AuthorizationRevision(context.Context) (uint64, error) {
	return 1 + s.revision, s.persistErr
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
	repo.revision++
	repo.snapshotErr = errors.New("source unavailable")
	if err := service.Rebuild(context.Background()); err == nil {
		t.Fatal("Rebuild() unexpectedly succeeded")
	}
	if enforcer.Ready() {
		t.Fatal("enforcer remained ready after snapshot failed")
	}
}

type blockedSnapshot struct {
	rev, loads       atomic.Uint64
	entered, release chan struct{}
}

func (s *blockedSnapshot) AuthorizationRevision(context.Context) (uint64, error) {
	return s.rev.Load(), nil
}
func (s *blockedSnapshot) AuthorizationSnapshot(ctx context.Context) (repository.AuthorizationSnapshot, error) {
	if s.loads.Add(1) == 1 {
		close(s.entered)
		select {
		case <-s.release:
		case <-ctx.Done():
			return repository.AuthorizationSnapshot{}, ctx.Err()
		}
		return (&authorizationRepositoryStub{}).AuthorizationSnapshot(ctx)
	}
	return repository.AuthorizationSnapshot{}, nil
}
func TestLateSnapshotCannotResurrectGrant(t *testing.T) {
	e, err := authz.NewMemory()
	if err != nil {
		t.Fatal(err)
	}
	source := &blockedSnapshot{entered: make(chan struct{}), release: make(chan struct{})}
	source.rev.Store(1)
	svc := NewAuthorizationService(source, e)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if err := svc.Rebuild(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	<-source.entered
	source.rev.Store(2)
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if svc.Rebuild(canceled) == nil {
		t.Fatal("accepted an interrupted wait")
	}
	close(source.release)
	wg.Wait()
	if e.Revision() != 2 || source.loads.Load() != 2 {
		t.Fatalf("revision=%d loads=%d", e.Revision(), source.loads.Load())
	}
	if ok, err := e.Enforce(t.Context(), "user:42", "user:list"); err != nil || ok {
		t.Fatalf("mixed policy: %v %v", ok, err)
	}
}
