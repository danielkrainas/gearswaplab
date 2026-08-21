package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/danielkrainas/gearswaplab/backend/internal/store"
	"github.com/danielkrainas/gearswaplab/backend/internal/store/postgres"
)

// A gear set is a gear expression; the plain case is the slots wrapped in the
// node that means "these slots".
func cureGear() map[string]any {
	return map[string]any{
		"id":   "gear-1",
		"kind": "gearset",
		"slots": map[string]any{
			"head": map[string]any{"name": "Vanya Hood"},
			"body": map[string]any{
				"name":     "Councilor's Garb",
				"augments": []any{"Path: A"},
			},
		},
	}
}

func seedGearset(t *testing.T, st *postgres.Store, owner uuid.UUID, projectID *uuid.UUID, name string) *store.Gearset {
	t.Helper()

	gearset, err := st.CreateGearset(context.Background(), store.NewGearset{
		OwnerID:   owner,
		ProjectID: projectID,
		Name:      name,
		Gear:      cureGear(),
	})
	if err != nil {
		t.Fatalf("seed gearset %s: %v", name, err)
	}
	return gearset
}

func TestCreateAndReadGearset(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "gearset-owner@example.com")
	project := seedProject(t, st, owner.ID, "WHM", store.VisibilityPrivate)

	created, err := st.CreateGearset(ctx, store.NewGearset{
		OwnerID:     owner.ID,
		ProjectID:   &project.ID,
		Name:        "cure",
		Description: ptr("Cure potency"),
		Tags:        []string{"healing"},
		Gear:        cureGear(),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Scope() != store.GearsetScopeProject {
		t.Errorf("scope = %q, want project", created.Scope())
	}

	found, err := st.GearsetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("by id: %v", err)
	}
	if found.Name != "cure" || len(found.Tags) != 1 || found.Tags[0] != "healing" {
		t.Errorf("gearset = %+v", found)
	}
	// The slot document round-trips through JSONB whole, augments included.
	if fmt.Sprint(found.Gear) != fmt.Sprint(cureGear()) {
		t.Errorf("gear = %v, want %v", found.Gear, cureGear())
	}

	library := seedGearset(t, st, owner.ID, nil, "library cure")
	if library.Scope() != store.GearsetScopeLibrary {
		t.Errorf("scope = %q, want library", library.Scope())
	}
}

// A name identifies a gearset within its scope, and nowhere further.
func TestGearsetNamesAreUniquePerScope(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "gearset-names@example.com")
	other := seedUser(t, st, "gearset-names-other@example.com")
	project := seedProject(t, st, owner.ID, "WHM", store.VisibilityPrivate)
	second := seedProject(t, st, owner.ID, "BLM", store.VisibilityPrivate)

	seedGearset(t, st, owner.ID, &project.ID, "cure")
	seedGearset(t, st, owner.ID, nil, "cure")

	t.Run("twice in one project", func(t *testing.T) {
		_, err := st.CreateGearset(ctx, store.NewGearset{
			OwnerID: owner.ID, ProjectID: &project.ID, Name: "CURE", Gear: cureGear(),
		})
		if !errors.Is(err, store.ErrNameTaken) {
			t.Errorf("err = %v, want ErrNameTaken", err)
		}
	})

	t.Run("twice in one library", func(t *testing.T) {
		_, err := st.CreateGearset(ctx, store.NewGearset{
			OwnerID: owner.ID, Name: "Cure", Gear: cureGear(),
		})
		if !errors.Is(err, store.ErrNameTaken) {
			t.Errorf("err = %v, want ErrNameTaken", err)
		}
	})

	// The same name in another project, another library, or the other scope of
	// the same owner is a different gearset.
	t.Run("elsewhere is fine", func(t *testing.T) {
		seedGearset(t, st, owner.ID, &second.ID, "cure")
		seedGearset(t, st, other.ID, nil, "cure")
	})
}

func TestUpdateGearsetWritesTheWholeSet(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "gearset-update@example.com")

	created, err := st.CreateGearset(ctx, store.NewGearset{
		OwnerID:     owner.ID,
		Name:        "cure",
		Description: ptr("first"),
		Tags:        []string{"healing"},
		Gear:        cureGear(),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	updated, err := st.UpdateGearset(ctx, created.ID, store.GearsetUpdate{
		Name: "cure ii",
		Gear: map[string]any{"id": "gear-2", "kind": "gearset",
			"slots": map[string]any{"head": map[string]any{"name": "Piety Cap"}}},
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Name != "cure ii" {
		t.Errorf("name = %q", updated.Name)
	}
	// Fields left out of the new state are cleared rather than kept: a gearset
	// is edited as a whole set.
	if updated.Description != nil {
		t.Errorf("description = %v, want it cleared", updated.Description)
	}
	if len(updated.Tags) != 0 {
		t.Errorf("tags = %v, want them cleared", updated.Tags)
	}
	if slots, ok := updated.Gear["slots"].(map[string]any); !ok || len(slots) != 1 {
		t.Errorf("gear = %v, want it replaced", updated.Gear)
	}
	if !updated.UpdatedAt.After(created.UpdatedAt) {
		t.Error("updated_at did not move forward")
	}
}

func TestUpdateGearsetIntoATakenName(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "gearset-rename@example.com")

	seedGearset(t, st, owner.ID, nil, "cure")
	other := seedGearset(t, st, owner.ID, nil, "nuking")

	_, err := st.UpdateGearset(ctx, other.ID, store.GearsetUpdate{Name: "Cure", Gear: cureGear()})
	if !errors.Is(err, store.ErrNameTaken) {
		t.Errorf("err = %v, want ErrNameTaken", err)
	}

	// Renaming a gearset to the name it already has is not a conflict with
	// itself.
	if _, err := st.UpdateGearset(ctx, other.ID, store.GearsetUpdate{Name: "nuking", Gear: cureGear()}); err != nil {
		t.Errorf("renaming to its own name: %v", err)
	}
}

func TestProjectGearsetsAndLibraryAreSeparate(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "gearset-scopes@example.com")
	project := seedProject(t, st, owner.ID, "WHM", store.VisibilityPrivate)

	seedGearset(t, st, owner.ID, &project.ID, "zeta")
	seedGearset(t, st, owner.ID, &project.ID, "alpha")
	seedGearset(t, st, owner.ID, nil, "library only")

	found, err := st.ProjectGearsets(ctx, project.ID)
	if err != nil {
		t.Fatalf("project gearsets: %v", err)
	}
	if len(found) != 2 || found[0].Name != "alpha" || found[1].Name != "zeta" {
		t.Fatalf("gearsets = %+v, want the project's two, by name", found)
	}

	page, err := st.ListLibraryGearsets(ctx, store.GearsetQuery{OwnerID: owner.ID, Limit: 10})
	if err != nil {
		t.Fatalf("library: %v", err)
	}
	if len(page) != 1 || page[0].Name != "library only" {
		t.Fatalf("library = %+v, want only the library set", page)
	}
}

func TestListLibraryGearsetsFiltersAndPages(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "library-filters@example.com")
	other := seedUser(t, st, "library-filters-other@example.com")

	const total = 5
	for i := range total {
		_, err := st.CreateGearset(ctx, store.NewGearset{
			OwnerID: owner.ID,
			Name:    fmt.Sprintf("set %d", i),
			Tags:    []string{"magic"},
			Gear:    cureGear(),
		})
		if err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}
	seedGearset(t, st, owner.ID, nil, "untagged")
	seedGearset(t, st, other.ID, nil, "someone else's")

	t.Run("by tag", func(t *testing.T) {
		tag := "magic"
		rows, err := st.ListLibraryGearsets(ctx, store.GearsetQuery{
			OwnerID: owner.ID, Tag: &tag, Limit: 10,
		})
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		if len(rows) != total {
			t.Fatalf("rows = %d, want %d tagged sets", len(rows), total)
		}
	})

	t.Run("one owner at a time", func(t *testing.T) {
		rows, err := st.ListLibraryGearsets(ctx, store.GearsetQuery{OwnerID: other.ID, Limit: 10})
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		if len(rows) != 1 || rows[0].Name != "someone else's" {
			t.Fatalf("rows = %+v", rows)
		}
	})

	t.Run("paging walks every row once", func(t *testing.T) {
		seen := map[uuid.UUID]bool{}
		var cursor *store.GearsetCursor

		for page := 0; ; page++ {
			if page > total+1 {
				t.Fatal("paging did not terminate")
			}

			rows, err := st.ListLibraryGearsets(ctx, store.GearsetQuery{
				OwnerID: owner.ID, Limit: 2, Cursor: cursor,
			})
			if err != nil {
				t.Fatalf("page %d: %v", page, err)
			}
			if len(rows) == 0 {
				break
			}
			for _, gearset := range rows {
				if seen[gearset.ID] {
					t.Fatalf("%q appeared twice", gearset.Name)
				}
				seen[gearset.ID] = true
			}

			last := rows[len(rows)-1]
			cursor = &store.GearsetCursor{UpdatedAt: last.UpdatedAt, ID: last.ID}
		}

		if len(seen) != total+1 {
			t.Errorf("saw %d gearsets, want %d", len(seen), total+1)
		}
	})
}

func TestDeleteGearset(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "gearset-delete@example.com")
	gearset := seedGearset(t, st, owner.ID, nil, "doomed")

	if err := st.DeleteGearset(ctx, gearset.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := st.GearsetByID(ctx, gearset.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
	if err := st.DeleteGearset(ctx, gearset.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("second delete: err = %v, want ErrNotFound", err)
	}
}

// A job-scoped gearset belongs to its project; a library one belongs to its
// account. Each goes with what it hangs off.
func TestGearsetsCascade(t *testing.T) {
	st, pool := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "gearset-cascade@example.com")

	t.Run("with the project", func(t *testing.T) {
		project := seedProject(t, st, owner.ID, "WHM", store.VisibilityPrivate)
		gearset := seedGearset(t, st, owner.ID, &project.ID, "job scoped")

		if err := st.DeleteProject(ctx, project.ID); err != nil {
			t.Fatalf("delete project: %v", err)
		}
		if _, err := st.GearsetByID(ctx, gearset.ID); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("gearset survived its project: err = %v", err)
		}
	})

	t.Run("with the account", func(t *testing.T) {
		doomed := seedUser(t, st, "gearset-cascade-doomed@example.com")
		gearset := seedGearset(t, st, doomed.ID, nil, "library")

		if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, doomed.ID); err != nil {
			t.Fatalf("delete user: %v", err)
		}
		if _, err := st.GearsetByID(ctx, gearset.ID); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("gearset survived its owner: err = %v", err)
		}
	})
}

func TestGearsetConstraints(t *testing.T) {
	st, pool := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "gearset-constraints@example.com")

	t.Run("name cannot be blank", func(t *testing.T) {
		_, err := st.CreateGearset(ctx, store.NewGearset{OwnerID: owner.ID, Name: "   "})
		if err == nil {
			t.Fatal("accepted a blank name")
		}
	})

	t.Run("slots must be an object", func(t *testing.T) {
		_, err := pool.Exec(ctx, `
			INSERT INTO gearsets (owner_id, name, slots)
			VALUES ($1, 'bad', '[]'::jsonb)`, owner.ID)
		if err == nil {
			t.Fatal("accepted slots that are not an object")
		}
	})
}

func TestGearsetNotFound(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()

	if _, err := st.GearsetByID(ctx, uuid.New()); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("by id: err = %v, want ErrNotFound", err)
	}
	if _, err := st.UpdateGearset(ctx, uuid.New(), store.GearsetUpdate{Name: "x"}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("update: err = %v, want ErrNotFound", err)
	}
}
