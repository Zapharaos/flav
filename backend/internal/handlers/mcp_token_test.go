package handlers

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Zapharaos/flav/backend/internal/auth/events"
	"github.com/Zapharaos/flav/backend/internal/auth/mcptokens"
	"github.com/google/uuid"
	"github.com/spf13/viper"
)

func TestResolveTokenExpiry(t *testing.T) {
	viper.SetConfigFile("../../config/config.yaml")
	t.Cleanup(viper.Reset)
	if err := viper.ReadInConfig(); err != nil {
		t.Fatal(err)
	}
	days := func(n int) *int { return &n }
	for name, tc := range map[string]struct {
		requested *int
		want      int // 0 = never expires
	}{
		"omitted":  {nil, 90},
		"explicit": {days(7), 7},
		"never":    {days(0), 0},
		"too long": {days(1000), 365},
	} {
		got := resolveTokenExpiry(tc.requested)
		if tc.want == 0 {
			if got != nil {
				t.Errorf("%s: expires at %v, want never", name, got)
			}
			continue
		}
		if got == nil || got.Sub(time.Now().AddDate(0, 0, tc.want)).Abs() > time.Minute {
			t.Errorf("%s: expires at %v, want in %d days", name, got, tc.want)
		}
	}
}

func TestTokenActivityIsForItsOwner(t *testing.T) {
	db := newTestDB(t)
	t.Cleanup(events.ReplaceGlobals(events.NewPostgresRepository(db)))
	owner, other := newTestUser(t), newTestUser(t)
	token := mcptokens.MCPToken{ID: uuid.New(), UserID: owner.ID, Name: "Claude", TokenHash: uuid.NewString()}
	if err := mcptokens.NewPostgresRepository(db).Create(token); err != nil {
		t.Fatal(err)
	}
	events.Record(httptest.NewRequest("POST", "/", nil), events.Action{
		UserID: &owner.ID, Type: events.EventMCPTool, Source: events.SourceMCP, MCPTokenID: &token.ID,
		Metadata: map[string]any{"mcpTool": "recipe_delete"},
	})

	rec := call(ListMCPTokenActivity, owner, token.ID.String(), "")
	wantAnswer(t, rec, 200, `"tool":"recipe_delete","status":"success"`)
	if rec := call(ListMCPTokenActivity, other, token.ID.String(), ""); strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("someone else reads %s", rec.Body)
	}
}
