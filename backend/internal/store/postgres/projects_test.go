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

func seedUser(t *testing.T, st *postgres.Store, email string) *store.User {
	t.Helper()

	user, err := st.CreateUser(context.Background(), store.NewUser{
		Email:        ptr(email),
		PasswordHash: ptr("hash"),
		DisplayName:  email,
	})
	if err != nil {
		t.Fatalf("seed user %s: %v", email, err)
	}
	return user
}

func seedProject(t *testing.T, st *postgres.Store, owner uuid.UUID, name string, visibility store.Visibility) *store.Project {
	t.Helper()

	project, err := st.CreateProject(context.Background(), store.NewProject{
		OwnerID:    owner,
		Name:       name,
		Visibility: visibility,
		Framework:  store.FrameworkRef{ID: "snugswap", Version: "1.0.0"},
	})
	if err != nil {
		t.Fatalf("seed project %s: %v", name, err)
	}
	return project
}

func TestCreateAndReadProject(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "owner@example.com")

	tree := map[string]any{"version": float64(1), "registrations": []any{}}
	created, err := st.CreateProject(ctx, store.NewProject{
		OwnerID:     owner.ID,
		Name:        "WHM Endgame",
		Description: ptr("cure sets"),
		Job:         ptr("WHM"),
		Visibility:  store.VisibilityPublic,
		Framework:   store.FrameworkRef{ID: "snugswap", Version: "1.0.0"},
		Tree:        tree,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.ID == uuid.Nil {
		t.Error("no id assigned")
	}

	found, err := st.ProjectByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("by id: %v", err)
	}
	if found.Name != "WHM Endgame" || found.Visibility != store.VisibilityPublic {
		t.Errorf("project = %+v", found)
	}
	if found.Framework.ID != "snugswap" || found.Framework.Version != "1.0.0" {
		t.Errorf("framework = %+v", found.Framework)
	}
	if fmt.Sprint(found.Tree) != fmt.Sprint(tree) {
		t.Errorf("tree = %v, want %v", found.Tree, tree)
	}
}

// A project with no tree supplied still has a usable one.
func TestCreateProjectDefaultsTreeAndVisibility(t *testing.T) {
	st, _ := newTestStore(t)
	owner := seedUser(t, st, "defaults@example.com")

	project, err := st.CreateProject(context.Background(), store.NewProject{
		OwnerID:   owner.ID,
		Name:      "Bare",
		Framework: store.FrameworkRef{ID: "snugswap", Version: "1.0.0"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if project.Visibility != store.VisibilityPrivate {
		t.Errorf("visibility = %q, want private", project.Visibility)
	}
	if project.Tree == nil || len(project.Tree) != 0 {
		t.Errorf("tree = %v, want an empty object", project.Tree)
	}
}

// These are schema constraints, so only a real database can prove them.
func TestProjectConstraints(t *testing.T) {
	st, pool := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "constraints@example.com")

	t.Run("name cannot be blank", func(t *testing.T) {
		_, err := st.CreateProject(ctx, store.NewProject{
			OwnerID: owner.ID, Name: "   ",
			Framework: store.FrameworkRef{ID: "snugswap", Version: "1.0.0"},
		})
		if err == nil {
			t.Fatal("accepted a blank name")
		}
	})

	t.Run("visibility must be known", func(t *testing.T) {
		_, err := pool.Exec(ctx, `
			INSERT INTO projects (owner_id, name, visibility, framework_id, framework_version)
			VALUES ($1, 'Bad', 'secret', 'snugswap', '1.0.0')`, owner.ID)
		if err == nil {
			t.Fatal("accepted an unknown visibility")
		}
	})

	t.Run("tree must be an object", func(t *testing.T) {
		_, err := pool.Exec(ctx, `
			INSERT INTO projects (owner_id, name, framework_id, framework_version, tree)
			VALUES ($1, 'Bad', 'snugswap', '1.0.0', '[]'::jsonb)`, owner.ID)
		if err == nil {
			t.Fatal("accepted a tree that is not an object")
		}
	})
}

func TestUpdateProjectLeavesOmittedFieldsAlone(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "update@example.com")

	project, err := st.CreateProject(ctx, store.NewProject{
		OwnerID:     owner.ID,
		Name:        "Before",
		Description: ptr("keep me"),
		Job:         ptr("SMN"),
		Framework:   store.FrameworkRef{ID: "snugswap", Version: "1.0.0"},
		Tree:        map[string]any{"version": float64(1)},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	updated, err := st.UpdateProject(ctx, project.ID, store.ProjectUpdate{Name: ptr("After")})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Name != "After" {
		t.Errorf("name = %q", updated.Name)
	}
	if updated.Description == nil || *updated.Description != "keep me" {
		t.Errorf("description = %v, want it untouched", updated.Description)
	}
	if updated.Job == nil || *updated.Job != "SMN" {
		t.Errorf("job = %v, want it untouched", updated.Job)
	}
	if fmt.Sprint(updated.Tree) != fmt.Sprint(map[string]any{"version": float64(1)}) {
		t.Errorf("tree = %v, want it untouched", updated.Tree)
	}
	if !updated.UpdatedAt.After(project.UpdatedAt) {
		t.Error("updated_at did not move forward")
	}
}

func TestUpdateProjectReplacesTree(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "tree@example.com")
	project := seedProject(t, st, owner.ID, "Tree", store.VisibilityPrivate)

	tree := map[string]any{"version": float64(2), "registrations": []any{"idle"}}
	updated, err := st.UpdateProject(ctx, project.ID, store.ProjectUpdate{Tree: tree})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if fmt.Sprint(updated.Tree) != fmt.Sprint(tree) {
		t.Errorf("tree = %v, want %v", updated.Tree, tree)
	}
}

func TestDeleteProject(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "delete@example.com")
	project := seedProject(t, st, owner.ID, "Doomed", store.VisibilityPrivate)

	if err := st.DeleteProject(ctx, project.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := st.ProjectByID(ctx, project.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
	if err := st.DeleteProject(ctx, project.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("second delete: err = %v, want ErrNotFound", err)
	}
}

// Deleting the source of a fork must not delete the fork; it only loses the
// backreference.
func TestDeletingASourceLeavesForksInPlace(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "source@example.com")
	source := seedProject(t, st, owner.ID, "Source", store.VisibilityPublic)

	fork, err := st.CreateProject(ctx, store.NewProject{
		OwnerID:      owner.ID,
		Name:         "Fork",
		Framework:    store.FrameworkRef{ID: "snugswap", Version: "1.0.0"},
		ForkedFromID: &source.ID,
	})
	if err != nil {
		t.Fatalf("create fork: %v", err)
	}

	if err := st.DeleteProject(ctx, source.ID); err != nil {
		t.Fatalf("delete source: %v", err)
	}

	found, err := st.ProjectByID(ctx, fork.ID)
	if err != nil {
		t.Fatalf("fork was removed with its source: %v", err)
	}
	if found.ForkedFromID != nil {
		t.Errorf("forked_from_id = %v, want nil after the source was deleted", found.ForkedFromID)
	}
}

// Deleting an account takes its projects with it.
func TestDeletingAUserCascadesToProjects(t *testing.T) {
	st, pool := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "cascade-projects@example.com")
	project := seedProject(t, st, owner.ID, "Owned", store.VisibilityPrivate)

	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, owner.ID); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	if _, err := st.ProjectByID(ctx, project.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("project survived its owner: err = %v", err)
	}
}

func TestListProjectsVisibility(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()

	owner := seedUser(t, st, "viewer@example.com")
	other := seedUser(t, st, "other@example.com")

	seedProject(t, st, owner.ID, "mine private", store.VisibilityPrivate)
	seedProject(t, st, owner.ID, "mine public", store.VisibilityPublic)
	seedProject(t, st, other.ID, "theirs private", store.VisibilityPrivate)
	seedProject(t, st, other.ID, "theirs public", store.VisibilityPublic)

	rows, err := st.ListProjects(ctx, store.ProjectQuery{ViewerID: owner.ID, Limit: 10})
	if err != nil {
		t.Fatalf("list: %v", err)
	}

	names := map[string]bool{}
	for _, project := range rows {
		names[project.Name] = true
	}
	for _, want := range []string{"mine private", "mine public", "theirs public"} {
		if !names[want] {
			t.Errorf("%q missing", want)
		}
	}
	if names["theirs private"] {
		t.Error("another user's private project leaked into the listing")
	}

	// Listing leaves the tree behind unless it is asked for.
	for _, project := range rows {
		if project.Tree != nil {
			t.Errorf("%q carried a tree", project.Name)
		}
	}
}

func TestListProjectsFilters(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()

	owner := seedUser(t, st, "filter-owner@example.com")
	other := seedUser(t, st, "filter-other@example.com")
	seedProject(t, st, owner.ID, "mine", store.VisibilityPrivate)
	seedProject(t, st, other.ID, "theirs public", store.VisibilityPublic)

	t.Run("by owner", func(t *testing.T) {
		rows, err := st.ListProjects(ctx, store.ProjectQuery{
			ViewerID: owner.ID, OwnerID: &owner.ID, Limit: 10,
		})
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		if len(rows) != 1 || rows[0].Name != "mine" {
			t.Fatalf("rows = %+v, want only the caller's project", rows)
		}
	})

	t.Run("by visibility", func(t *testing.T) {
		public := store.VisibilityPublic
		rows, err := st.ListProjects(ctx, store.ProjectQuery{
			ViewerID: owner.ID, Visibility: &public, Limit: 10,
		})
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		if len(rows) != 1 || rows[0].Name != "theirs public" {
			t.Fatalf("rows = %+v, want only the public project", rows)
		}
	})

	t.Run("tree on request", func(t *testing.T) {
		rows, err := st.ListProjects(ctx, store.ProjectQuery{
			ViewerID: owner.ID, OwnerID: &owner.ID, Limit: 10, IncludeTree: true,
		})
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		if len(rows) != 1 || rows[0].Tree == nil {
			t.Fatalf("rows = %+v, want a tree", rows)
		}
	})
}

// Keyset paging has to walk every row exactly once, including when several
// share an updated_at.
func TestListProjectsPagesWithoutGapsOrRepeats(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "pager@example.com")

	const total = 7
	for i := range total {
		seedProject(t, st, owner.ID, fmt.Sprintf("project %d", i), store.VisibilityPrivate)
	}

	seen := map[uuid.UUID]bool{}
	var cursor *store.ProjectCursor

	for page := 0; ; page++ {
		if page > total {
			t.Fatal("paging did not terminate")
		}

		rows, err := st.ListProjects(ctx, store.ProjectQuery{
			ViewerID: owner.ID, Limit: 3, Cursor: cursor,
		})
		if err != nil {
			t.Fatalf("page %d: %v", page, err)
		}
		if len(rows) == 0 {
			break
		}

		for _, project := range rows {
			if seen[project.ID] {
				t.Fatalf("%q appeared twice", project.Name)
			}
			seen[project.ID] = true
		}

		last := rows[len(rows)-1]
		cursor = &store.ProjectCursor{UpdatedAt: last.UpdatedAt, ID: last.ID}
	}

	if len(seen) != total {
		t.Errorf("saw %d projects, want %d", len(seen), total)
	}
}

func TestProjectNotFound(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()

	if _, err := st.ProjectByID(ctx, uuid.New()); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("by id: err = %v, want ErrNotFound", err)
	}
	if _, err := st.UpdateProject(ctx, uuid.New(), store.ProjectUpdate{Name: ptr("x")}); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("update: err = %v, want ErrNotFound", err)
	}
}
