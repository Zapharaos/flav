package family

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Zapharaos/flav/backend/internal/utils/dbutils"
	"github.com/Zapharaos/flav/backend/migrations"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

// newTestGroup returns a repository and a group with an owner and one plain member.
// Skips when FLAV_TEST_DB_DSN is not set.
func newTestGroup(t *testing.T) (repo Repository, groupID, owner, member uuid.UUID) {
	t.Helper()
	dsn := os.Getenv("FLAV_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("set FLAV_TEST_DB_DSN to run family DB integration tests")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := migrations.Migrate(db.DB); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	insertUser := func() uuid.UUID {
		id := uuid.New()
		db.MustExec(`INSERT INTO users (id, email, first_name, last_name, updated_at)
		             VALUES ($1, $2, 'T', 'U', now())`, id, id.String()+"@test.local")
		return id
	}
	repo, owner, member = NewPostgresRepository(db), insertUser(), insertUser()

	if groupID, err = repo.CreateGroup(owner, "Home"); err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	inv, err := repo.CreateInvitation(groupID, owner, member, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatalf("CreateInvitation: %v", err)
	}
	if err := repo.AcceptInvitation(inv, member); err != nil {
		t.Fatalf("AcceptInvitation: %v", err)
	}
	return repo, groupID, owner, member
}

func TestOwnerCannotLeaveWithoutAnotherAdmin(t *testing.T) {
	repo, groupID, owner, member := newTestGroup(t)

	if err := repo.LeaveGroup(groupID, owner); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("owner leaving plain members = %v, want ErrLastAdmin", err)
	}
	if err := repo.SetMemberRole(groupID, owner, member, RoleAdmin); err != nil {
		t.Fatalf("SetMemberRole: %v", err)
	}
	if err := repo.LeaveGroup(groupID, owner); err != nil {
		t.Fatalf("owner leaving an admin behind: %v", err)
	}
	// Alone now: leaving deletes the group.
	if err := repo.LeaveGroup(groupID, member); err != nil {
		t.Fatalf("last member leaving: %v", err)
	}
	if _, found, err := repo.GetGroup(groupID); err != nil || found {
		t.Errorf("empty group: found=%v err=%v, want it deleted", found, err)
	}
}

func TestOnlyAdminCanLeaveWhileOwnerStays(t *testing.T) {
	repo, groupID, owner, member := newTestGroup(t)

	if err := repo.SetMemberRole(groupID, owner, member, RoleAdmin); err != nil {
		t.Fatalf("SetMemberRole: %v", err)
	}
	if err := repo.LeaveGroup(groupID, member); err != nil {
		t.Errorf("admin leaving while the owner stays: %v", err)
	}
}

func TestOwnerCannotBeRemoved(t *testing.T) {
	repo, groupID, owner, member := newTestGroup(t)

	if err := repo.SetMemberRole(groupID, owner, member, RoleAdmin); err != nil {
		t.Fatalf("SetMemberRole: %v", err)
	}
	if err := repo.RemoveMember(groupID, member, owner); !errors.Is(err, ErrForbidden) {
		t.Errorf("admin removing the owner = %v, want ErrForbidden", err)
	}
	if err := repo.RemoveMember(groupID, owner, uuid.New()); !errors.Is(err, ErrNotMember) {
		t.Errorf("removing a stranger = %v, want ErrNotMember", err)
	}
	if err := repo.RemoveMember(groupID, owner, member); err != nil {
		t.Errorf("owner removing an admin: %v", err)
	}
}

func TestShareDefaultsArePersonalAndApplied(t *testing.T) {
	repo, groupID, owner, member := newTestGroup(t)
	conn := repo.(*PostgresRepository).conn

	if err := repo.SetShareDefaults(groupID, owner, ShareDefaults{ShareRecipes: true}); err != nil {
		t.Fatalf("SetShareDefaults: %v", err)
	}
	if err := repo.SetShareDefaults(groupID, uuid.New(), ShareDefaults{}); !errors.Is(err, ErrNotMember) {
		t.Errorf("SetShareDefaults by a stranger = %v, want ErrNotMember", err)
	}
	for user, want := range map[uuid.UUID]ShareDefaults{owner: {ShareRecipes: true}, member: {ShareRecipes: true, SharePlanning: true}} {
		if f, _, err := repo.GetFamily(user, groupID); err != nil || f.ShareDefaults != want {
			t.Errorf("defaults = %+v (%v), want %+v", f.ShareDefaults, err, want)
		}
	}

	// Only the matching default grants the new item to the family.
	planID := uuid.New()
	conn.MustExec(`INSERT INTO meal_plans (id, user_id, name, updated_at) VALUES ($1, $2, 'Week', now())`, planID, owner)
	for column, want := range map[string]int{dbutils.ShareRecipes: 1, dbutils.SharePlanning: 0} {
		tx := conn.MustBegin()
		if err := dbutils.SetFamilyGrantsTx(tx.Tx, "meal_plan_family_shares", "meal_plan_id", column, planID, owner, nil); err != nil {
			t.Fatalf("SetFamilyGrantsTx: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		var got int
		if err := conn.Get(&got, `SELECT count(*) FROM meal_plan_family_shares WHERE meal_plan_id = $1`, planID); err != nil || got != want {
			t.Errorf("%s: %d grants (%v), want %d", column, got, err, want)
		}
	}
}
