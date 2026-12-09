package rbac

import (
	"context"
	"errors"
	"testing"

	"github.com/voxpupuli/enterprise-console/internal/testdb"
)

// testStore builds a Store against a real Postgres instance from
// CONSOLE_TEST_POSTGRES_DSN, skipping if it isn't set - mirrors
// internal/classifier's testStore pattern.
func testStore(t *testing.T) *Store {
	t.Helper()

	pool := testdb.Pool(t)
	s := NewStore(pool)
	ensureStandingAdmin(t, s)
	return s
}

// ensureStandingAdmin makes sure the shared test database has an
// administrator no test creates or removes. The console refuses any
// change that would leave nobody with rbac:admin, so without one, a test
// that creates its own administrator could not delete it afterwards on a
// fresh database - CI's, or a new developer's - and would leave it behind
// for the next run to trip over. A real console always has its bootstrap
// admin; this stands in for it.
func ensureStandingAdmin(t *testing.T, s *Store) {
	t.Helper()
	ctx := context.Background()
	const name = "rbac-tests-standing-admin"
	role, err := s.GetRoleByName(ctx, name)
	if errors.Is(err, ErrNotFound) {
		role, err = s.CreateRole(ctx, name, []string{"rbac:admin"})
	}
	if err != nil && !errors.Is(err, ErrDuplicateName) {
		t.Fatalf("standing admin role: %v", err)
	}
	if errors.Is(err, ErrDuplicateName) {
		// Created by a test running at the same moment.
		if role, err = s.GetRoleByName(ctx, name); err != nil {
			t.Fatalf("standing admin role: %v", err)
		}
	}
	user, err := s.CreateUser(ctx, name, "standing-admin-password")
	if errors.Is(err, ErrDuplicateName) {
		if user, err = s.GetUserByUsername(ctx, name); err != nil {
			t.Fatalf("standing admin user: %v", err)
		}
	} else if err != nil {
		t.Fatalf("standing admin user: %v", err)
	}
	if err := s.AssignRole(ctx, user.ID, role.ID); err != nil {
		t.Fatalf("standing admin role assignment: %v", err)
	}
}
