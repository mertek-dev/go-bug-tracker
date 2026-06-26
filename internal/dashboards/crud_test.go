package dashboards

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestCreateDashboardSeedsDefaultsAndScopes(t *testing.T) {
	st, db := newStore(t)
	ctx := context.Background()
	seedProject(t, db, "p1", 1)

	// Project dashboard: default widgets, no "projects" widget.
	pd, err := st.CreateDashboard(ctx, "p1", "  My Board  ", "u1")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	if pd.Name != "My Board" {
		t.Errorf("name = %q, want trimmed 'My Board'", pd.Name)
	}
	if pd.ProjectID != "p1" {
		t.Errorf("project_id = %q, want p1", pd.ProjectID)
	}
	if len(pd.Widgets) == 0 {
		t.Fatal("expected seeded default widgets")
	}
	for _, w := range pd.Widgets {
		if w.Type == "projects" {
			t.Error("project dashboard should not seed a 'projects' widget")
		}
	}

	// Global dashboard: includes a "projects" widget.
	gd, err := st.CreateDashboard(ctx, "", "Global", "u1")
	if err != nil {
		t.Fatalf("create global: %v", err)
	}
	if gd.ProjectID != "" {
		t.Errorf("global project_id = %q, want empty", gd.ProjectID)
	}
	hasProjects := false
	for _, w := range gd.Widgets {
		if w.Type == "projects" {
			hasProjects = true
		}
	}
	if !hasProjects {
		t.Error("global dashboard should seed a 'projects' widget")
	}

	// List scoping: project list has only p1's; global list has only global.
	pl, _ := st.ListDashboards(ctx, "p1")
	if len(pl) != 1 || pl[0].ID != pd.ID {
		t.Errorf("project list = %+v, want [%s]", pl, pd.ID)
	}
	gl, _ := st.ListDashboards(ctx, "")
	if len(gl) != 1 || gl[0].ID != gd.ID {
		t.Errorf("global list = %+v, want [%s]", gl, gd.ID)
	}

	// Empty name is rejected.
	if _, err := st.CreateDashboard(ctx, "p1", "   ", "u1"); !errors.Is(err, ErrInvalid) {
		t.Errorf("empty name err = %v, want ErrInvalid", err)
	}
}

func TestUpdateDashboardReplacesWidgets(t *testing.T) {
	st, db := newStore(t)
	ctx := context.Background()
	seedProject(t, db, "p1", 1)
	d, err := st.CreateDashboard(ctx, "p1", "Board", "u1")
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	widgets := []Widget{
		{Type: "kpi", Title: "Errors", Width: "full", Config: json.RawMessage(`{"metric":"events"}`)},
		{Type: "top_issues", Width: "bogus", Config: json.RawMessage(`not json`)},
	}
	up, err := st.UpdateDashboard(ctx, d.ID, "Renamed", widgets)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if up.Name != "Renamed" {
		t.Errorf("name = %q, want Renamed", up.Name)
	}
	if len(up.Widgets) != 2 {
		t.Fatalf("widgets = %d, want 2", len(up.Widgets))
	}
	// Positions reassigned in order; bad width normalized to half; bad config → {}.
	if up.Widgets[0].Position != 0 || up.Widgets[1].Position != 1 {
		t.Errorf("positions = %d/%d, want 0/1", up.Widgets[0].Position, up.Widgets[1].Position)
	}
	if up.Widgets[1].Width != "half" {
		t.Errorf("bad width = %q, want normalized 'half'", up.Widgets[1].Width)
	}
	if string(up.Widgets[1].Config) != "{}" {
		t.Errorf("bad config = %q, want '{}'", up.Widgets[1].Config)
	}

	// Invalid widget type rejects the whole update.
	bad := []Widget{{Type: "evil", Width: "half", Config: json.RawMessage(`{}`)}}
	if _, err := st.UpdateDashboard(ctx, d.ID, "x", bad); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad type err = %v, want ErrInvalid", err)
	}

	// Update of a missing dashboard is not-found.
	if _, err := st.UpdateDashboard(ctx, "nope", "x", nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing update err = %v, want ErrNotFound", err)
	}
}

func TestDeleteDashboard(t *testing.T) {
	st, db := newStore(t)
	ctx := context.Background()
	seedProject(t, db, "p1", 1)
	d, _ := st.CreateDashboard(ctx, "p1", "Board", "u1")

	if err := st.DeleteDashboard(ctx, d.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := st.GetDashboard(ctx, d.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("get after delete err = %v, want ErrNotFound", err)
	}
	if err := st.DeleteDashboard(ctx, d.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("double delete err = %v, want ErrNotFound", err)
	}
}
