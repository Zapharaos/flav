package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Zapharaos/flav/backend/internal/app"
	"github.com/Zapharaos/flav/backend/internal/auth/users"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/storage"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// A video ticket opens one video, as long as its session lives and its user can read the recipe.
func TestVideoTicket(t *testing.T) {
	db := newTestDB(t)
	t.Cleanup(recipes.ReplaceGlobals(recipes.NewPostgresRepository(db)))
	t.Cleanup(storage.ReplaceGlobals(storage.NewLocalStorage(t.TempDir())))
	owner, stranger := newTestUser(t), newTestUser(t)
	in := recipes.RecipeInput{Title: "Pie", Servings: 2}
	in.Normalize()
	recipeID, err := recipes.R().Create(owner.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	videoID, key := uuid.New(), "recipes/"+uuid.NewString()+".mp4"
	if _, err := storage.R().Save(key, strings.NewReader("0123456789")); err != nil {
		t.Fatal(err)
	}
	if err := recipes.R().CreateRecipeImage(recipes.RecipeImage{ID: videoID, RecipeID: recipeID, UserID: owner.ID,
		Role: recipes.ImageVideo, FileName: "a.mp4", StorageKey: key, MimeType: "video/mp4", SizeBytes: 10}); err != nil {
		t.Fatal(err)
	}

	ticket := func(user users.UserWithRoles, session uuid.UUID) string {
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("id", recipeID.String())
		rctx.URLParams.Add("imageId", videoID.String())
		ctx := context.WithValue(context.Background(), chi.RouteCtxKey, rctx)
		ctx = context.WithValue(ctx, app.ContextKeyUser, user)
		ctx = context.WithValue(ctx, app.ContextKeyJTI, session.String())
		rec := httptest.NewRecorder()
		CreateVideoTicket(rec, httptest.NewRequest(http.MethodPost, "/", nil).WithContext(ctx))
		var answer videoTicket
		if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil || answer.Ticket == "" {
			t.Fatalf("ticket: %d %s", rec.Code, rec.Body)
		}
		return answer.Ticket
	}
	play := func(ticket string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/?ticket="+ticket, nil)
		req.Header.Set("Range", "bytes=2-4")
		rec := httptest.NewRecorder()
		StreamVideo(rec, req)
		return rec
	}

	session := uuid.New()
	if _, err := db.Exec(`INSERT INTO user_sessions (jti, user_id, expires_at) VALUES ($1, $2, $3)`, session, owner.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	link := ticket(owner, session)
	for range 2 { // a browser asks for a video piece by piece
		if rec := play(link); rec.Code != http.StatusPartialContent || rec.Body.String() != "234" {
			t.Errorf("owner: %d %q", rec.Code, rec.Body)
		}
	}
	for name, bad := range map[string]string{"unknown": "x", "none": "", "no access": ticket(stranger, uuid.New())} {
		if rec := play(bad); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", name, rec.Code)
		}
	}
	if _, err := users.R().RevokeUserSession(session, owner.ID); err != nil {
		t.Fatal(err)
	}
	if rec := play(link); rec.Code != http.StatusNotFound {
		t.Errorf("after the logout: %d, want 404", rec.Code)
	}
}
