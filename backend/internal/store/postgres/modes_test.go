package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/danielkrainas/gearswaplab/backend/internal/store"
)

func idleMode() store.NewMode {
	return store.NewMode{
		Name:            "IdleMode",
		Kind:            store.ModeKindCycle,
		Values:          []string{"Normal", "DT"},
		InitialValue:    ptr("Normal"),
		Shortcut:        ptr("^f1"),
		GearsetMappings: map[string]string{"Normal": "idle", "DT": "idle_dt"},
	}
}

func TestReplaceProjectModes(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "modes@example.com")
	project := seedProject(t, st, owner.ID, "WHM", store.VisibilityPrivate)

	stored, err := st.ReplaceProjectModes(ctx, project.ID, []store.NewMode{
		idleMode(),
		{Name: "WSMode", Kind: store.ModeKindBoolean, InitialValue: ptr("false")},
	})
	if err != nil {
		t.Fatalf("replace: %v", err)
	}
	if len(stored) != 2 {
		t.Fatalf("stored %d modes, want 2", len(stored))
	}

	found, err := st.ProjectModes(ctx, project.ID)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	// The list comes back in the order it was written, which is the order the
	// editor showed.
	if len(found) != 2 || found[0].Name != "IdleMode" || found[1].Name != "WSMode" {
		t.Fatalf("modes = %+v", found)
	}
	if len(found[0].Values) != 2 || found[0].Values[0] != "Normal" {
		t.Errorf("values = %v, want them in order", found[0].Values)
	}
	if found[0].InitialValue == nil || *found[0].InitialValue != "Normal" {
		t.Errorf("initial_value = %v", found[0].InitialValue)
	}
	// A boolean mode's two values belong to the framework, so it stores none.
	if len(found[1].Values) != 0 {
		t.Errorf("boolean values = %v, want none", found[1].Values)
	}
	if found[0].Shortcut == nil || *found[0].Shortcut != "^f1" {
		t.Errorf("shortcut = %v, want ^f1", found[0].Shortcut)
	}
	// The mappings round-trip through JSONB whole.
	if found[0].GearsetMappings["DT"] != "idle_dt" {
		t.Errorf("gearset_mappings = %v", found[0].GearsetMappings)
	}
	if len(found[1].GearsetMappings) != 0 {
		t.Errorf("gearset_mappings = %v, want none", found[1].GearsetMappings)
	}

	t.Run("replacing drops what was there", func(t *testing.T) {
		if _, err := st.ReplaceProjectModes(ctx, project.ID, []store.NewMode{idleMode()}); err != nil {
			t.Fatalf("replace: %v", err)
		}

		found, err := st.ProjectModes(ctx, project.ID)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if len(found) != 1 || found[0].Name != "IdleMode" {
			t.Fatalf("modes = %+v, want only IdleMode", found)
		}
	})

	t.Run("an empty list clears them", func(t *testing.T) {
		if _, err := st.ReplaceProjectModes(ctx, project.ID, nil); err != nil {
			t.Fatalf("replace: %v", err)
		}
		if found, _ := st.ProjectModes(ctx, project.ID); len(found) != 0 {
			t.Errorf("modes = %+v, want none", found)
		}
	})
}

// The tree refers to modes by name, so the database refuses two that differ
// only in case rather than trusting the service to catch it.
func TestProjectModeNamesAreUnique(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "modes-unique@example.com")
	project := seedProject(t, st, owner.ID, "WHM", store.VisibilityPrivate)

	_, err := st.ReplaceProjectModes(ctx, project.ID, []store.NewMode{
		idleMode(),
		{Name: "idlemode", Kind: store.ModeKindCycle, Values: []string{"x"}},
	})
	if !errors.Is(err, store.ErrNameTaken) {
		t.Fatalf("err = %v, want ErrNameTaken", err)
	}

	// The failed write left nothing behind.
	if found, _ := st.ProjectModes(ctx, project.ID); len(found) != 0 {
		t.Errorf("modes = %+v, want the whole write rolled back", found)
	}
}

func TestReplaceModesOnMissingProject(t *testing.T) {
	st, _ := newTestStore(t)

	_, err := st.ReplaceProjectModes(context.Background(), uuid.New(), []store.NewMode{idleMode()})
	if !errors.Is(err, store.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

// These are schema constraints, so only a real database can prove them.
func TestProjectModeConstraints(t *testing.T) {
	st, pool := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "mode-constraints@example.com")
	project := seedProject(t, st, owner.ID, "WHM", store.VisibilityPrivate)

	cases := map[string]store.NewMode{
		"blank name":     {Name: "  ", Kind: store.ModeKindCycle, Values: []string{"Normal"}},
		"cycle of none":  {Name: "IdleMode", Kind: store.ModeKindCycle, Values: []string{}},
		"boolean values": {Name: "WSMode", Kind: store.ModeKindBoolean, Values: []string{"off", "on"}},
		"initial value it does not have": {
			Name: "IdleMode", Kind: store.ModeKindCycle,
			Values: []string{"Normal"}, InitialValue: ptr("DT"),
		},
		"boolean starting at neither": {
			Name: "WSMode", Kind: store.ModeKindBoolean, InitialValue: ptr("on"),
		},
	}

	for name, mode := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := st.ReplaceProjectModes(ctx, project.ID, []store.NewMode{mode}); err == nil {
				t.Fatal("the database accepted it")
			}
		})
	}

	t.Run("unknown kind", func(t *testing.T) {
		_, err := pool.Exec(ctx, `
			INSERT INTO project_modes (project_id, position, name, kind, mode_values)
			VALUES ($1, 0, 'IdleMode', 'dial', ARRAY['Normal'])`, project.ID)
		if err == nil {
			t.Fatal("the database accepted an unknown kind")
		}
	})
}

// Modes belong to their project and go with it.
func TestDeletingAProjectRemovesItsModes(t *testing.T) {
	st, pool := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "mode-cascade@example.com")
	project := seedProject(t, st, owner.ID, "WHM", store.VisibilityPrivate)

	if _, err := st.ReplaceProjectModes(ctx, project.ID, []store.NewMode{idleMode()}); err != nil {
		t.Fatalf("replace: %v", err)
	}
	if err := st.DeleteProject(ctx, project.ID); err != nil {
		t.Fatalf("delete project: %v", err)
	}

	var remaining int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM project_modes WHERE project_id = $1`, project.ID).Scan(&remaining); err != nil {
		t.Fatalf("count modes: %v", err)
	}
	if remaining != 0 {
		t.Errorf("%d modes outlived their project", remaining)
	}
}
