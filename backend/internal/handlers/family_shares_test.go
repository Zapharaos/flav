package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Zapharaos/flav/backend/internal/family"
	"github.com/google/uuid"
)

// memberOf answers ListMemberContexts with a single group.
type memberOf struct {
	family.Repository
	group uuid.UUID
}

func (m memberOf) ListMemberContexts(uuid.UUID) ([]family.MemberContext, error) {
	return []family.MemberContext{{GroupID: m.group, Role: family.RoleMember}}, nil
}

// An owner who left a family keeps the grants made to it: saving the entity must accept
// them, but not a new grant to a group they are not in.
func TestValidateFamilyIDsUpdateKeepsLeftFamily(t *testing.T) {
	current, left, stranger := uuid.New(), uuid.New(), uuid.New()
	defer family.ReplaceGlobals(memberOf{group: current})()
	granted := func(_, _ uuid.UUID) ([]uuid.UUID, error) { return []uuid.UUID{left}, nil }

	for name, c := range map[string]struct {
		ids  *[]uuid.UUID
		want bool
	}{
		"omitted":       {nil, true},
		"private":       {&[]uuid.UUID{}, true},
		"left, granted": {&[]uuid.UUID{left, current}, true},
		"never granted": {&[]uuid.UUID{left, stranger}, false},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPut, "/", nil)
		if got := validateFamilyIDsUpdate(w, r, uuid.New(), uuid.New(), c.ids, granted); got != c.want {
			t.Errorf("%s: ok=%v, want %v", name, got, c.want)
		}
		if !c.want && w.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, w.Code)
		}
	}
}

// Revoking from a family the owner left is allowed, sharing with it is not.
func TestBulkShareMembershipOnlyForNewGrants(t *testing.T) {
	defer family.ReplaceGlobals(memberOf{group: uuid.New()})()
	body := `{"familyIds":["` + uuid.NewString() + `"]}`

	for _, share := range []bool{true, false} {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		if _, ok := decodeBulkShare(httptest.NewRecorder(), r, uuid.New(), share); ok == share {
			t.Errorf("share=%v: ok=%v, want %v", share, ok, !share)
		}
	}
}
