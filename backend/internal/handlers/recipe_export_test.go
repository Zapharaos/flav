package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Zapharaos/flav/backend/internal/kvstore"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/google/uuid"
)

// ownRecipes answers List for one user only.
type ownRecipes struct {
	recipes.Repository
	owner uuid.UUID
}

func (o ownRecipes) List(userID uuid.UUID, _ recipes.ListFilter) ([]recipes.RecipeWithRelations, int64, error) {
	if userID != o.owner {
		return nil, 0, recipes.ErrNotFound
	}
	return nil, 0, nil
}

func TestExportTicketWorksOnce(t *testing.T) {
	owner := uuid.New()
	defer kvstore.ReplaceGlobals(kvstore.NewMemoryStore())()
	defer recipes.ReplaceGlobals(ownRecipes{owner: owner})()

	order := `{"UserID":"` + owner.String() + `","Videos":false}`
	if err := kvstore.R().Set(t.Context(), exportTicketPrefix+"good", order, exportTicketTTL); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		query string
		want  int
	}{{"", 404}, {"?ticket=", 404}, {"?ticket=wrong", 404}, {"?ticket=good", 200}, {"?ticket=good", 404}} {
		w := httptest.NewRecorder()
		DownloadRecipesExport(w, httptest.NewRequest(http.MethodGet, "/exports/recipes"+c.query, nil))
		if w.Code != c.want {
			t.Errorf("%q: status %d, want %d", c.query, w.Code, c.want)
		}
	}
}
