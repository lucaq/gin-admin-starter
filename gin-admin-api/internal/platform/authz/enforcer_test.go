package authz

import (
	"context"
	"testing"
)

func TestEnforcerProjection(t *testing.T) {
	enforcer, err := NewMemory()
	if err != nil {
		t.Fatalf("NewMemory() error = %v", err)
	}
	if err := enforcer.ReplaceProjection(
		[][]string{{"role:operator", "user:list"}, {"role:operator", "user:edit"}},
		[][]string{{"user:42", "role:operator"}},
	); err != nil {
		t.Fatalf("ReplaceProjection() error = %v", err)
	}
	if err := enforcer.MarkReady(); err != nil {
		t.Fatalf("MarkReady() error = %v", err)
	}

	allowed, err := enforcer.Enforce(context.Background(), "user:42", "user:list")
	if err != nil || !allowed {
		t.Fatalf("Enforce(user:list) = %v, %v", allowed, err)
	}
	allowed, err = enforcer.Enforce(context.Background(), "user:42", "roles:edit")
	if err != nil {
		t.Fatalf("Enforce(roles:edit) error = %v", err)
	}
	if allowed {
		t.Fatal("Enforce(roles:edit) unexpectedly allowed")
	}
}

func TestEnforcerFailsClosedWhileProjectionIsUnready(t *testing.T) {
	enforcer, err := NewMemory()
	if err != nil {
		t.Fatalf("NewMemory() error = %v", err)
	}
	if err := enforcer.ReplaceProjection(
		[][]string{{"role:operator", "user:list"}},
		[][]string{{"user:42", "role:operator"}},
	); err != nil {
		t.Fatalf("ReplaceProjection() error = %v", err)
	}
	if allowed, err := enforcer.Enforce(context.Background(), "user:42", "user:list"); err == nil || allowed {
		t.Fatalf("unready Enforce() = %v, %v; want fail closed", allowed, err)
	}
	if err := enforcer.MarkReady(); err != nil {
		t.Fatalf("MarkReady() error = %v", err)
	}
	if allowed, err := enforcer.Enforce(context.Background(), "user:42", "user:list"); err != nil || !allowed {
		t.Fatalf("ready Enforce() = %v, %v", allowed, err)
	}
	enforcer.MarkUnready()
	if allowed, err := enforcer.Enforce(context.Background(), "user:42", "user:list"); err == nil || allowed {
		t.Fatalf("MarkUnready Enforce() = %v, %v; want fail closed", allowed, err)
	}
}
