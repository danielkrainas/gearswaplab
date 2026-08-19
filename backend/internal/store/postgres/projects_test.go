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

	t.Run("by star", func(t *testing.T) {
		starred := seedProject(t, st, other.ID, "starred public", store.VisibilityPublic)
		if _, err := st.SetProjectStar(ctx, starred.ID, owner.ID, true); err != nil {
			t.Fatalf("star: %v", err)
		}
		// Another user's star must not pull a project into this listing.
		if _, err := st.SetProjectStar(ctx, starred.ID, other.ID, true); err != nil {
			t.Fatalf("star: %v", err)
		}
		theirs := seedProject(t, st, other.ID, "unstarred public", store.VisibilityPublic)
		if _, err := st.SetProjectStar(ctx, theirs.ID, other.ID, true); err != nil {
			t.Fatalf("star: %v", err)
		}

		rows, err := st.ListProjects(ctx, store.ProjectQuery{
			ViewerID: owner.ID, StarredBy: &owner.ID, Limit: 10,
		})
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		if len(rows) != 1 || rows[0].Name != "starred public" {
			t.Fatalf("rows = %+v, want only the project this viewer starred", rows)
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

// Ranking by stars is a different ORDER BY and a different cursor, both of
// which are the database's to get right, so this is the only place that can
// say whether a page of a ranked listing continues where the last one ended.
func TestListProjectsRankedByStarsPagesInOrder(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "ranker@example.com")

	// Five projects and five accounts to star them with, so the counts are
	// 4, 3, 2, 1, 0 and every page boundary falls between two of them.
	names := []string{"four", "three", "two", "one", "none"}
	projects := make([]*store.Project, len(names))
	for i, name := range names {
		projects[i] = seedProject(t, st, owner.ID, name, store.VisibilityPublic)
	}
	for i := range 4 {
		fan := seedUser(t, st, fmt.Sprintf("fan-%d@example.com", i))
		for j := range 4 - i {
			if _, err := st.SetProjectStar(ctx, projects[j].ID, fan.ID, true); err != nil {
				t.Fatalf("star: %v", err)
			}
		}
	}

	seen := []string{}
	counts := []int{}
	var cursor *store.ProjectCursor

	for page := 0; ; page++ {
		if page > len(names) {
			t.Fatal("paging did not terminate")
		}

		rows, err := st.ListProjects(ctx, store.ProjectQuery{
			ViewerID: owner.ID, Sort: store.SortStars, Limit: 2, Cursor: cursor,
		})
		if err != nil {
			t.Fatalf("page %d: %v", page, err)
		}
		if len(rows) == 0 {
			break
		}

		for _, project := range rows {
			seen = append(seen, project.Name)
			counts = append(counts, project.StarCount)
		}

		last := rows[len(rows)-1]
		stars := last.StarCount
		cursor = &store.ProjectCursor{UpdatedAt: last.UpdatedAt, ID: last.ID, Stars: &stars}
	}

	want := []string{"four", "three", "two", "one", "none"}
	if len(seen) != len(want) {
		t.Fatalf("saw %v, want %v", seen, want)
	}
	for i := range want {
		if seen[i] != want[i] {
			t.Fatalf("order = %v, want %v", seen, want)
		}
		if counts[i] != len(want)-1-i {
			t.Errorf("%q reported %d stars, want %d", seen[i], counts[i], len(want)-1-i)
		}
	}
}

// The version and the row that explains it move together, in one transaction,
// and a project takes its history with it when it goes — both of which are the
// database's to enforce.
func TestProjectVersionsMoveWithTheProject(t *testing.T) {
	st, pool := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "versioner@example.com")

	project := seedProject(t, st, owner.ID, "Versioned", store.VisibilityPrivate)
	if project.Version != 1 {
		t.Fatalf("version = %d, want a new project to start at 1", project.Version)
	}

	// Created counts as the first version, so the history is complete rather
	// than starting at whatever save happened next.
	versions, err := st.ProjectVersions(ctx, project.ID)
	if err != nil {
		t.Fatalf("versions: %v", err)
	}
	if len(versions) != 1 || versions[0].Version != 1 || versions[0].Reason != nil {
		t.Fatalf("history = %+v, want one unexplained first version", versions)
	}

	reason := "Reworked the idle sets"
	recorded, err := st.RecordProjectVersion(ctx, project.ID, &reason)
	if err != nil {
		t.Fatalf("record: %v", err)
	}
	if recorded.Version != 2 || recorded.Reason == nil || *recorded.Reason != reason {
		t.Errorf("recorded = %+v, want version 2 with its reason", recorded)
	}

	if _, err := st.RecordProjectVersion(ctx, project.ID, nil); err != nil {
		t.Fatalf("record: %v", err)
	}

	read, err := st.ProjectByID(ctx, project.ID)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if read.Version != 3 {
		t.Errorf("project version = %d, want 3", read.Version)
	}

	versions, err = st.ProjectVersions(ctx, project.ID)
	if err != nil {
		t.Fatalf("versions: %v", err)
	}
	if len(versions) != 3 || versions[0].Version != 3 || versions[2].Version != 1 {
		t.Fatalf("history = %+v, want three entries newest first", versions)
	}

	if _, err := st.RecordProjectVersion(ctx, uuid.New(), nil); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("recording against a missing project: err = %v, want ErrNotFound", err)
	}

	// A fork records which version it took, and keeps that number after the
	// source has moved on and after it is gone.
	version := read.Version
	fork, err := st.CreateProject(ctx, store.NewProject{
		OwnerID: owner.ID, Name: "Fork", Visibility: store.VisibilityPrivate,
		Framework:    store.FrameworkRef{ID: "snugswap", Version: "1.0.0"},
		ForkedFromID: &project.ID, ForkedFromVersion: &version,
	})
	if err != nil {
		t.Fatalf("fork: %v", err)
	}

	if err := st.DeleteProject(ctx, project.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}

	read, err = st.ProjectByID(ctx, fork.ID)
	if err != nil {
		t.Fatalf("read fork: %v", err)
	}
	if read.ForkedFromVersion == nil || *read.ForkedFromVersion != 3 {
		t.Errorf("forked_from_version = %v, want it kept at 3", read.ForkedFromVersion)
	}

	// The deleted project's history goes with it.
	var left int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM project_versions WHERE project_id = $1`, project.ID).Scan(&left); err != nil {
		t.Fatalf("count versions: %v", err)
	}
	if left != 0 {
		t.Errorf("%d version rows outlived the project", left)
	}
}

func TestSetProjectStar(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "star-owner@example.com")
	fan := seedUser(t, st, "star-fan@example.com")
	project := seedProject(t, st, owner.ID, "Starred", store.VisibilityPublic)

	steps := []struct {
		name    string
		user    uuid.UUID
		starred bool
		want    int
	}{
		{"first star", fan.ID, true, 1},
		{"the same user again", fan.ID, true, 1},
		{"a second user", owner.ID, true, 2},
		{"one user unstars", fan.ID, false, 1},
		{"the same user again", fan.ID, false, 1},
	}

	for _, step := range steps {
		count, err := st.SetProjectStar(ctx, project.ID, step.user, step.starred)
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if count != step.want {
			t.Errorf("%s: count = %d, want %d", step.name, count, step.want)
		}
	}

	// The count reported by a read is the same one starring returned.
	found, err := st.ProjectByID(ctx, project.ID)
	if err != nil {
		t.Fatalf("by id: %v", err)
	}
	if found.StarCount != 1 {
		t.Errorf("star_count = %d, want 1", found.StarCount)
	}

	rows, err := st.ListProjects(ctx, store.ProjectQuery{ViewerID: owner.ID, Limit: 10})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	for _, row := range rows {
		if row.ID == project.ID && row.StarCount != 1 {
			t.Errorf("listed star_count = %d, want 1", row.StarCount)
		}
	}
}

// One user may star a project once: the constraint is the schema's, not the
// application's, so only a real database can prove it.
func TestProjectStarsAreUniquePerUser(t *testing.T) {
	st, pool := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "unique-star@example.com")
	project := seedProject(t, st, owner.ID, "Once", store.VisibilityPublic)

	if _, err := pool.Exec(ctx, `
		INSERT INTO project_stars (project_id, user_id) VALUES ($1, $2)`,
		project.ID, owner.ID); err != nil {
		t.Fatalf("first star: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO project_stars (project_id, user_id) VALUES ($1, $2)`,
		project.ID, owner.ID); err == nil {
		t.Fatal("the same user starred the same project twice")
	}
}

func TestStarredProjects(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "starred-by-owner@example.com")
	fan := seedUser(t, st, "starred-by-fan@example.com")

	starred := seedProject(t, st, owner.ID, "Starred", store.VisibilityPublic)
	plain := seedProject(t, st, owner.ID, "Plain", store.VisibilityPublic)

	if _, err := st.SetProjectStar(ctx, starred.ID, fan.ID, true); err != nil {
		t.Fatalf("star: %v", err)
	}

	got, err := st.StarredProjects(ctx, fan.ID, []uuid.UUID{starred.ID, plain.ID})
	if err != nil {
		t.Fatalf("starred projects: %v", err)
	}
	if !got[starred.ID] {
		t.Error("the starred project is missing")
	}
	if got[plain.ID] {
		t.Error("an unstarred project came back starred")
	}

	// Another user's stars are not this user's.
	got, err = st.StarredProjects(ctx, owner.ID, []uuid.UUID{starred.ID})
	if err != nil {
		t.Fatalf("starred projects: %v", err)
	}
	if got[starred.ID] {
		t.Error("one user's star showed up as another's")
	}
}

func TestStarringAMissingProjectIsNotFound(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	user := seedUser(t, st, "star-nothing@example.com")

	if _, err := st.SetProjectStar(ctx, uuid.New(), user.ID, true); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

// Stars belong to a project and a user; losing either takes the star with it,
// and the count has to follow.
func TestDeletingAccountsAndProjectsRemovesStars(t *testing.T) {
	st, pool := newTestStore(t)
	ctx := context.Background()
	owner := seedUser(t, st, "star-cascade-owner@example.com")
	fan := seedUser(t, st, "star-cascade-fan@example.com")

	t.Run("deleting the starring account", func(t *testing.T) {
		project := seedProject(t, st, owner.ID, "Admired", store.VisibilityPublic)
		if _, err := st.SetProjectStar(ctx, project.ID, fan.ID, true); err != nil {
			t.Fatalf("star: %v", err)
		}

		if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, fan.ID); err != nil {
			t.Fatalf("delete user: %v", err)
		}

		found, err := st.ProjectByID(ctx, project.ID)
		if err != nil {
			t.Fatalf("by id: %v", err)
		}
		if found.StarCount != 0 {
			t.Errorf("star_count = %d, want 0 once the starring account is gone", found.StarCount)
		}
	})

	t.Run("deleting the project", func(t *testing.T) {
		project := seedProject(t, st, owner.ID, "Doomed", store.VisibilityPublic)
		if _, err := st.SetProjectStar(ctx, project.ID, owner.ID, true); err != nil {
			t.Fatalf("star: %v", err)
		}

		if err := st.DeleteProject(ctx, project.ID); err != nil {
			t.Fatalf("delete project: %v", err)
		}

		var remaining int
		if err := pool.QueryRow(ctx, `
			SELECT count(*) FROM project_stars WHERE project_id = $1`,
			project.ID).Scan(&remaining); err != nil {
			t.Fatalf("count stars: %v", err)
		}
		if remaining != 0 {
			t.Errorf("%d stars outlived their project", remaining)
		}
	})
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
