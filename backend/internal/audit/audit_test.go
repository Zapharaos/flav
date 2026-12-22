package audit

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Zapharaos/flav/backend/internal/app"
	"github.com/Zapharaos/flav/backend/internal/auth/events"
	"github.com/Zapharaos/flav/backend/internal/auth/users"
	"github.com/Zapharaos/flav/backend/migrations"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

func TestMiddlewareRecordsAndListingFilters(t *testing.T) {
	dsn := os.Getenv("FLAV_TEST_DB_DSN")
	if dsn == "" {
		t.Skip("set FLAV_TEST_DB_DSN to run audit DB integration tests")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := migrations.Migrate(db.DB); err != nil {
		t.Fatal(err)
	}
	events.ReplaceGlobals(events.NewPostgresRepository(db))
	repo := users.NewPostgresRepository(db)
	user := users.User{Email: uuid.NewString() + "@Test.local", FirstName: "Al", LastName: "Ice"}
	if user.ID, err = repo.Create(users.UserFormRegister{User: user, Passwords: users.Passwords{Password: "secret-in-body"}}); err != nil {
		t.Fatal(err)
	}

	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), app.ContextKeyUser, users.UserWithRoles{User: user})))
		})
	})
	r.Use(Middleware)
	r.Put("/api/v1/admin/users/{id}/password", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusForbidden) })
	r.Delete("/api/v1/user/me", func(w http.ResponseWriter, r *http.Request) {
		if err := repo.Delete(user.ID); err != nil {
			t.Error(err)
		}
		SetUser(r, nil, user.Email)
	})
	send := func(method, target string) {
		req := httptest.NewRequest(method, target, strings.NewReader(`{"password":"secret-in-body"}`))
		req.RemoteAddr = "203.0.113.9:1"
		r.ServeHTTP(httptest.NewRecorder(), req)
	}
	list := func(f events.AuthEventFilter) events.AuthEventPage {
		page, err := events.R().ListAuthEvents(f)
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	wait := func(f events.AuthEventFilter) events.AuthEvent {
		for range 100 {
			if page := list(f); page.Total > 0 {
				return page.Items[0]
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("no event for %+v", f)
		return events.AuthEvent{}
	}

	target := uuid.NewString()
	send(http.MethodPut, "/api/v1/admin/users/"+target+"/password")
	ev := wait(events.AuthEventFilter{Search: target})
	if ev.EventType != events.EventPasswordReset || ev.Status != events.StatusFailure || ev.UserEmail != user.Email ||
		*ev.ResourceType != "user" || *ev.ResourceID != target || ev.Metadata["httpStatus"] != float64(403) {
		t.Errorf("event=%+v", ev)
	}
	if out, _ := json.Marshal(ev); strings.Contains(string(out), "secret-in-body") {
		t.Errorf("request body recorded: %s", out)
	}
	mine := events.AuthEventFilter{UserID: &user.ID}
	for name, c := range map[string]struct {
		search, status string
		want           int
	}{
		"part of the email": {user.Email[:20], "", 1},
		"ip":                {"203.0.113.9", "", 1},
		"status":            {"", events.StatusFailure, 1},
		"other status":      {"", events.StatusSuccess, 0},
		"no match":          {"nothing-like-this", "", 0},
	} {
		mine.Search, mine.Status = c.search, c.status
		if got := list(mine).Total; got != c.want {
			t.Errorf("%s: %d events, want %d", name, got, c.want)
		}
	}

	// A deleted account is still found by its email, through the hash.
	send(http.MethodDelete, "/api/v1/user/me")
	if ev := wait(events.AuthEventFilter{Search: user.Email, Types: []events.EventType{events.EventUserDelete}}); ev.UserID != nil {
		t.Errorf("event=%+v", ev)
	}
}
