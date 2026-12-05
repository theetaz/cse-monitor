package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

func TestWorkspaceLayoutsLifecycle(t *testing.T) {
	srv := newDBServer(t)
	https := map[string]string{"X-Forwarded-Proto": "https"}

	anon := &client{t: t, srv: srv}
	if rec := anon.do("GET", "/api/v1/workspace", "", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"personal":false`) {
		t.Fatalf("anonymous workspace = %d %s", rec.Code, rec.Body.String())
	}
	if rec := anon.do("POST", "/api/v1/workspace/layouts", `{"name":"x"}`, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous create = %d", rec.Code)
	}

	a := &client{t: t, srv: srv}
	if rec := a.do("POST", "/api/v1/auth/guest", "", https); rec.Code != http.StatusCreated {
		t.Fatalf("guest = %d", rec.Code)
	}

	// From a role template, activated.
	rec := a.do("POST", "/api/v1/workspace/layouts", `{"name":"  Morning   desk ","template":"trader","activate":true}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create from template = %d %s", rec.Code, rec.Body.String())
	}
	var trader struct {
		ID    int64  `json:"id"`
		Name  string `json:"name"`
		Role  string `json:"role"`
		State struct {
			Desk      string `json:"desk"`
			Dashboard struct {
				Widgets []map[string]any `json:"widgets"`
			} `json:"dashboard"`
		} `json:"state"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &trader); err != nil {
		t.Fatal(err)
	}
	if trader.Name != "Morning desk" || trader.Role != "trader" || trader.State.Desk != "multiview" || len(trader.State.Dashboard.Widgets) == 0 {
		t.Fatalf("trader layout = %+v", trader)
	}

	// A custom layout from a state document; unknown fields are dropped.
	rec = a.do("POST", "/api/v1/workspace/layouts", `{"name":"Research","state":{"desk":"explorer","symbol":"comb.n0000","evil":"<script>"}}`, nil)
	if rec.Code != http.StatusCreated || strings.Contains(rec.Body.String(), "evil") || !strings.Contains(rec.Body.String(), `"COMB.N0000"`) {
		t.Fatalf("create custom = %d %s", rec.Code, rec.Body.String())
	}
	var research struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &research)

	// Invalid documents and duplicate names are refused.
	if rec := a.do("POST", "/api/v1/workspace/layouts", `{"name":"Bad","state":{"desk":"nope"}}`, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid desk = %d", rec.Code)
	}
	if rec := a.do("POST", "/api/v1/workspace/layouts", `{"name":"research"}`, nil); rec.Code != http.StatusCreated {
		t.Fatalf("names are case sensitive, want 201, got %d", rec.Code)
	}
	if rec := a.do("POST", "/api/v1/workspace/layouts", `{"name":"Research"}`, nil); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate name = %d", rec.Code)
	}

	// Rename and replace state.
	rec = a.do("POST", fmt.Sprintf("/api/v1/workspace/layouts/%d", research.ID), `{"name":"Deep research","state":{"desk":"dashboard","dashboard":{"widgets":[{"type":"indices","w":12,"h":1}]}}}`, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"Deep research"`) || !strings.Contains(rec.Body.String(), `"indices"`) {
		t.Fatalf("update = %d %s", rec.Code, rec.Body.String())
	}
	if rec := a.do("POST", fmt.Sprintf("/api/v1/workspace/layouts/%d", research.ID), `{"name":"Morning desk"}`, nil); rec.Code != http.StatusConflict {
		t.Fatalf("rename onto an existing name = %d", rec.Code)
	}

	// Another user cannot see or change these layouts.
	b := &client{t: t, srv: srv}
	b.do("POST", "/api/v1/auth/guest", "", https)
	if rec := b.do("GET", "/api/v1/workspace", "", nil); strings.Contains(rec.Body.String(), "Morning desk") {
		t.Fatal("layouts leaked to another user")
	}
	if rec := b.do("DELETE", fmt.Sprintf("/api/v1/workspace/layouts/%d", research.ID), "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-user delete = %d", rec.Code)
	}
	if rec := b.do("POST", fmt.Sprintf("/api/v1/workspace/layouts/%d/activate", research.ID), "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-user activate = %d", rec.Code)
	}

	// The workspace lists layouts in order with the active one.
	rec = a.do("GET", "/api/v1/workspace", "", nil)
	var ws struct {
		Personal bool  `json:"personal"`
		ActiveID int64 `json:"activeId"`
		Layouts  []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"layouts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &ws); err != nil {
		t.Fatal(err)
	}
	if !ws.Personal || ws.ActiveID != trader.ID || len(ws.Layouts) != 3 || ws.Layouts[0].Name != "Morning desk" {
		t.Fatalf("workspace = %+v", ws)
	}

	// Reorder: must list every layout once.
	if rec := a.do("POST", "/api/v1/workspace/layouts/order", fmt.Sprintf(`{"ids":[%d]}`, trader.ID), nil); rec.Code != http.StatusConflict {
		t.Fatalf("partial order = %d", rec.Code)
	}
	order := fmt.Sprintf(`{"ids":[%d,%d,%d]}`, ws.Layouts[2].ID, ws.Layouts[1].ID, ws.Layouts[0].ID)
	if rec := a.do("POST", "/api/v1/workspace/layouts/order", order, nil); rec.Code != http.StatusOK {
		t.Fatalf("order = %d %s", rec.Code, rec.Body.String())
	}
	rec = a.do("GET", "/api/v1/workspace", "", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &ws)
	if ws.Layouts[2].ID != trader.ID {
		t.Fatalf("order not applied: %+v", ws.Layouts)
	}

	// Deleting the active layout clears the pointer.
	if rec := a.do("DELETE", fmt.Sprintf("/api/v1/workspace/layouts/%d", trader.ID), "", nil); rec.Code != http.StatusOK {
		t.Fatalf("delete = %d", rec.Code)
	}
	if rec := a.do("GET", "/api/v1/workspace", "", nil); !strings.Contains(rec.Body.String(), `"activeId":null`) {
		t.Fatalf("active pointer kept after delete: %s", rec.Body.String())
	}

	// Shortcuts: validated, normalised and stored.
	if rec := a.do("POST", "/api/v1/workspace/shortcuts", `{"bindings":{"stock.next":"Mod+w"}}`, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("reserved shortcut = %d", rec.Code)
	}
	if rec := a.do("POST", "/api/v1/workspace/shortcuts", `{"bindings":{"stock.next":"j","stock.prev":"J"}}`, nil); rec.Code != http.StatusOK {
		t.Fatalf("shift letter is distinct from the letter: %d %s", rec.Code, rec.Body.String())
	}
	if rec := a.do("POST", "/api/v1/workspace/shortcuts", `{"bindings":{"stock.next":"j","stock.prev":"shift+J","desk.1":""}}`, nil); rec.Code != http.StatusOK {
		t.Fatalf("save shortcuts = %d %s", rec.Code, rec.Body.String())
	}
	if rec := a.do("GET", "/api/v1/workspace", "", nil); !strings.Contains(rec.Body.String(), `"stock.prev":"Shift+j"`) {
		t.Fatalf("shortcuts not stored: %s", rec.Body.String())
	}
}

func TestWorkspaceTemplatesPublic(t *testing.T) {
	srv := NewServer(store.NewMarketStore(cse.NewClient(), macro.NewClient()))
	c := &client{t: t, srv: srv}
	rec := c.do("GET", "/api/v1/workspace/templates", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("templates = %d", rec.Code)
	}
	for _, role := range []string{`"trader"`, `"analyst"`, `"macro"`, `"income"`, `"Mod+w"`} {
		if !strings.Contains(rec.Body.String(), role) {
			t.Errorf("templates payload lacks %s", role)
		}
	}
}
