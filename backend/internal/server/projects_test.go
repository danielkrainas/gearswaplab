package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/danielkrainas/gearswaplab/backend/internal/api"
)

// snugswap is the one target in the built-in catalog.
const snugswap = `{"id":"snugswap","version":"1.0.0"}`

func decodeProject(t *testing.T, rec *httptest.ResponseRecorder) api.Project {
	t.Helper()

	var project api.Project
	if err := json.Unmarshal(rec.Body.Bytes(), &project); err != nil {
		t.Fatalf("decode project from %q: %v", rec.Body.String(), err)
	}
	return project
}

func decodePage(t *testing.T, rec *httptest.ResponseRecorder) api.ProjectPage {
	t.Helper()

	var page api.ProjectPage
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode page from %q: %v", rec.Body.String(), err)
	}
	return page
}

func decodeStars(t *testing.T, rec *httptest.ResponseRecorder) api.ProjectStar {
	t.Helper()

	var stars api.ProjectStar
	if err := json.Unmarshal(rec.Body.Bytes(), &stars); err != nil {
		t.Fatalf("decode stars from %q: %v", rec.Body.String(), err)
	}
	return stars
}

// createProject makes a project and fails the test if it could not.
func createProject(t *testing.T, h http.Handler, token, name string, extra string) api.Project {
	t.Helper()

	body := fmt.Sprintf(`{"name":%q,"framework":%s%s}`, name, snugswap, extra)
	rec := doAuthed(t, h, http.MethodPost, "/v1/projects", body, token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %q: status = %d, want 201 (body %q)", name, rec.Code, rec.Body.String())
	}
	return decodeProject(t, rec)
}

func TestCreateProject(t *testing.T) {
	h, tokens := registerTestUser(t, "owner@example.com")

	project := createProject(t, h, tokens.AccessToken, "WHM Endgame", `,"job":"WHM","description":"cure sets"`)

	if project.Name != "WHM Endgame" {
		t.Errorf("name = %q", project.Name)
	}
	if project.Visibility != api.Private {
		t.Errorf("visibility = %q, want private by default", project.Visibility)
	}
	if project.Job == nil || *project.Job != "WHM" {
		t.Errorf("job = %v, want WHM", project.Job)
	}
	if project.Framework.Id != "snugswap" || project.Framework.Version != "1.0.0" {
		t.Errorf("framework = %+v", project.Framework)
	}
	if project.ForkedFrom != nil {
		t.Errorf("forked_from = %v, want none", project.ForkedFrom)
	}
	if project.CreatedAt.IsZero() || project.UpdatedAt.IsZero() {
		t.Error("timestamps not set")
	}
}

// A project can only target a framework the service can actually generate for.
func TestCreateProjectRejectsUnknownFramework(t *testing.T) {
	h, tokens := registerTestUser(t, "framework@example.com")

	rec := doAuthed(t, h, http.MethodPost, "/v1/projects",
		`{"name":"Nope","framework":{"id":"snugswap","version":"99.0.0"}}`, tokens.AccessToken)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != api.CodeBadRequest {
		t.Errorf("code = %q, want %q", got, api.CodeBadRequest)
	}
}

func TestCreateProjectRejectsBlankName(t *testing.T) {
	h, tokens := registerTestUser(t, "blank@example.com")

	rec := doAuthed(t, h, http.MethodPost, "/v1/projects",
		fmt.Sprintf(`{"name":"   ","framework":%s}`, snugswap), tokens.AccessToken)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", rec.Code, rec.Body.String())
	}
}

// The tree is the point of a project: it round-trips through PATCH and GET
// exactly as sent.
func TestUpdateProjectStoresTheCompositionTree(t *testing.T) {
	h, tokens := registerTestUser(t, "tree@example.com")
	project := createProject(t, h, tokens.AccessToken, "RDM", "")

	tree := `{"version":1,"registrations":[{"phase":"midcast","key":"Cure","gear":{"kind":"named_gearset","name":"cure"}}]}`
	rec := doAuthed(t, h, http.MethodPatch, "/v1/projects/"+project.Id.String(),
		fmt.Sprintf(`{"tree":%s}`, tree), tokens.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
	}

	rec = doAuthed(t, h, http.MethodGet, "/v1/projects/"+project.Id.String(), "", tokens.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("get: status = %d, want 200", rec.Code)
	}

	fetched := decodeProject(t, rec)
	if fetched.Tree == nil {
		t.Fatal("tree missing from the fetched project")
	}

	var want, got map[string]any
	if err := json.Unmarshal([]byte(tree), &want); err != nil {
		t.Fatalf("decode expected tree: %v", err)
	}
	roundTripped, err := json.Marshal(*fetched.Tree)
	if err != nil {
		t.Fatalf("re-encode tree: %v", err)
	}
	if err := json.Unmarshal(roundTripped, &got); err != nil {
		t.Fatalf("decode stored tree: %v", err)
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("tree round-tripped as %v, want %v", got, want)
	}
}

func TestUpdateProjectLeavesOmittedFieldsAlone(t *testing.T) {
	h, tokens := registerTestUser(t, "partial@example.com")
	project := createProject(t, h, tokens.AccessToken, "BLM", `,"job":"BLM","description":"nuking"`)

	rec := doAuthed(t, h, http.MethodPatch, "/v1/projects/"+project.Id.String(),
		`{"name":"BLM Reworked"}`, tokens.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
	}

	updated := decodeProject(t, rec)
	if updated.Name != "BLM Reworked" {
		t.Errorf("name = %q", updated.Name)
	}
	if updated.Job == nil || *updated.Job != "BLM" {
		t.Errorf("job = %v, want it untouched", updated.Job)
	}
	if updated.Description == nil || *updated.Description != "nuking" {
		t.Errorf("description = %v, want it untouched", updated.Description)
	}
}

func TestDeleteProject(t *testing.T) {
	h, tokens := registerTestUser(t, "delete@example.com")
	project := createProject(t, h, tokens.AccessToken, "SAM", "")

	rec := doAuthed(t, h, http.MethodDelete, "/v1/projects/"+project.Id.String(), "", tokens.AccessToken)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete: status = %d, want 204 (body %q)", rec.Code, rec.Body.String())
	}

	rec = doAuthed(t, h, http.MethodGet, "/v1/projects/"+project.Id.String(), "", tokens.AccessToken)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete: status = %d, want 404", rec.Code)
	}
}

// A private project must be invisible to everyone but its owner, and
// "invisible" has to mean 404 rather than 403 — a 403 would confirm it exists.
func TestPrivateProjectIsInvisibleToOthers(t *testing.T) {
	h, owner := registerTestUser(t, "private-owner@example.com")
	stranger := registerUser(t, h, "stranger@example.com")

	project := createProject(t, h, owner.AccessToken, "Secret WAR", "")
	path := "/v1/projects/" + project.Id.String()

	for name, call := range map[string]struct {
		method string
		body   string
	}{
		"get":    {http.MethodGet, ""},
		"patch":  {http.MethodPatch, `{"name":"Stolen"}`},
		"delete": {http.MethodDelete, ""},
		"fork":   {http.MethodPost, ""},
	} {
		t.Run(name, func(t *testing.T) {
			target := path
			if name == "fork" {
				target = path + "/fork"
			}
			rec := doAuthed(t, h, call.method, target, call.body, stranger.AccessToken)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404 (body %q)", rec.Code, rec.Body.String())
			}
		})
	}
}

// A public project is readable by anyone but still only editable by its owner,
// and there a 403 is the honest answer: the caller can already see it.
func TestPublicProjectIsReadableButNotEditableByOthers(t *testing.T) {
	h, owner := registerTestUser(t, "public-owner@example.com")
	stranger := registerUser(t, h, "reader@example.com")

	project := createProject(t, h, owner.AccessToken, "Shared PLD", `,"visibility":"public"`)
	path := "/v1/projects/" + project.Id.String()

	rec := doAuthed(t, h, http.MethodGet, path, "", stranger.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("get: status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
	}

	rec = doAuthed(t, h, http.MethodPatch, path, `{"name":"Hijacked"}`, stranger.AccessToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("patch: status = %d, want 403 (body %q)", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != api.CodeForbidden {
		t.Errorf("code = %q, want %q", got, api.CodeForbidden)
	}

	rec = doAuthed(t, h, http.MethodDelete, path, "", stranger.AccessToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("delete: status = %d, want 403", rec.Code)
	}
}

func TestForkCopiesIntoTheCallersAccount(t *testing.T) {
	h, owner := registerTestUser(t, "fork-source@example.com")
	forker := registerUser(t, h, "forker@example.com")

	source := createProject(t, h, owner.AccessToken, "Community DRK", `,"visibility":"public","job":"DRK"`)

	tree := `{"version":1,"registrations":[]}`
	rec := doAuthed(t, h, http.MethodPatch, "/v1/projects/"+source.Id.String(),
		fmt.Sprintf(`{"tree":%s}`, tree), owner.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("seed tree: status = %d", rec.Code)
	}

	rec = doAuthed(t, h, http.MethodPost, "/v1/projects/"+source.Id.String()+"/fork",
		`{"name":"My DRK"}`, forker.AccessToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("fork: status = %d, want 201 (body %q)", rec.Code, rec.Body.String())
	}

	fork := decodeProject(t, rec)
	if fork.Id == source.Id {
		t.Fatal("fork reused the source id")
	}
	if fork.Owner.Id == source.Owner.Id {
		t.Error("fork is still owned by the source owner")
	}
	if fork.Name != "My DRK" {
		t.Errorf("name = %q, want the requested name", fork.Name)
	}
	// A fork of a public project is private: publishing is the new owner's call.
	if fork.Visibility != api.Private {
		t.Errorf("visibility = %q, want private", fork.Visibility)
	}
	// Where it came from is named, not just identified: the page that shows
	// a fork says whose work it was and what they called it.
	if fork.ForkedFrom == nil || fork.ForkedFrom.Id != source.Id {
		t.Fatalf("forked_from = %v, want %v", fork.ForkedFrom, source.Id)
	}
	if fork.ForkedFrom.Name != source.Name {
		t.Errorf("forked_from.name = %q, want %q", fork.ForkedFrom.Name, source.Name)
	}
	if got := fork.ForkedFrom.Owner.Username; got == nil || *got != "fork-source" {
		t.Errorf("forked_from.owner.username = %v, want fork-source", got)
	}
	if fork.Job == nil || *fork.Job != "DRK" {
		t.Errorf("job = %v, want it copied", fork.Job)
	}
	if fork.Tree == nil || len(*fork.Tree) == 0 {
		t.Error("fork did not copy the composition tree")
	}

	// The source is untouched.
	rec = doAuthed(t, h, http.MethodGet, "/v1/projects/"+source.Id.String(), "", owner.AccessToken)
	if decodeProject(t, rec).Visibility != api.Public {
		t.Error("forking changed the source project")
	}
}

// A fork stands on its own: the modes and job-scoped gearsets the tree refers
// to by name come with it, and editing them does not reach back to the source.
func TestForkCopiesModesAndGearsets(t *testing.T) {
	h, owner := registerTestUser(t, "deep-fork-source@example.com")
	forker := registerUser(t, h, "deep-forker@example.com")

	source := createProject(t, h, owner.AccessToken, "Community WHM", `,"visibility":"public"`)
	sourcePath := "/v1/projects/" + source.Id.String()

	rec := doAuthed(t, h, http.MethodPut, sourcePath+"/modes", idleAndWeaponSkillModes, owner.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("seed modes: status = %d (body %q)", rec.Code, rec.Body.String())
	}
	rec = doAuthed(t, h, http.MethodPost, sourcePath+"/gearsets", cureSet, owner.AccessToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed gearset: status = %d (body %q)", rec.Code, rec.Body.String())
	}
	sourceGearset := decodeGearset(t, rec)

	rec = doAuthed(t, h, http.MethodPost, sourcePath+"/fork", "", forker.AccessToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("fork: status = %d, want 201 (body %q)", rec.Code, rec.Body.String())
	}
	fork := decodeProject(t, rec)
	forkPath := "/v1/projects/" + fork.Id.String()

	modes := decodeModes(t, doAuthed(t, h, http.MethodGet, forkPath+"/modes", "", forker.AccessToken))
	if len(modes) != 2 {
		t.Fatalf("fork has %d modes, want the source's 2", len(modes))
	}
	// Names are what the tree branches on, so they have to survive the copy.
	if modes[0].Name != "IdleMode" || modes[1].Name != "WSMode" {
		t.Errorf("modes came back as %q, %q", modes[0].Name, modes[1].Name)
	}
	if modes[0].GearsetMappings == nil || (*modes[0].GearsetMappings)["Normal"] != "idle" {
		t.Errorf("gearset_mappings = %v, want them copied", modes[0].GearsetMappings)
	}

	gearsets := decodeGearsets(t, doAuthed(t, h, http.MethodGet, forkPath+"/gearsets", "", forker.AccessToken))
	if len(gearsets) != 1 {
		t.Fatalf("fork has %d gearsets, want the source's 1", len(gearsets))
	}
	if gearsets[0].Name != "cure" {
		t.Errorf("gearset name = %q, want cure", gearsets[0].Name)
	}
	if gearsets[0].Id == sourceGearset.Id {
		t.Error("the fork points at the source's gearset rather than a copy of it")
	}

	// The copies are the fork's own records: replacing them leaves the source
	// exactly as it was.
	rec = doAuthed(t, h, http.MethodPut, forkPath+"/modes", `[{"name":"Only","kind":"boolean"}]`, forker.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("replace fork modes: status = %d (body %q)", rec.Code, rec.Body.String())
	}
	if sourceModes := decodeModes(t, doAuthed(t, h, http.MethodGet, sourcePath+"/modes", "", owner.AccessToken)); len(sourceModes) != 2 {
		t.Errorf("source has %d modes after the fork was edited, want 2", len(sourceModes))
	}
}

// Forking your own project is how you duplicate one.
func TestForkOwnProject(t *testing.T) {
	h, tokens := registerTestUser(t, "duplicate@example.com")
	source := createProject(t, h, tokens.AccessToken, "NIN v1", "")

	rec := doAuthed(t, h, http.MethodPost, "/v1/projects/"+source.Id.String()+"/fork", "", tokens.AccessToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %q)", rec.Code, rec.Body.String())
	}

	fork := decodeProject(t, rec)
	if fork.Name != source.Name {
		t.Errorf("name = %q, want the source name by default", fork.Name)
	}
	if fork.Id == source.Id {
		t.Error("fork reused the source id")
	}
}

// A project says whose it is, by the name everyone knows them by, so a page
// showing someone else's work can say who wrote it.
// Tags are the author's own labels for a project: written as a list, tidied on
// the way in, and carried by anything that copies the project.
func TestProjectTags(t *testing.T) {
	h, owner := registerTestUser(t, "tagger@example.com")
	forker := registerUser(t, h, "tag-forker@example.com")

	project := createProject(t, h, owner.AccessToken, "Tagged", `,"visibility":"public"`)
	if len(project.Tags) != 0 {
		t.Errorf("tags = %v, want none until some are given", project.Tags)
	}

	path := "/v1/projects/" + project.Id.String()

	// Blanks go, surrounding space goes, and a repeat in another case is the
	// same tag written twice.
	rec := doAuthed(t, h, http.MethodPatch, path,
		`{"tags":["  endgame ","cure","","CURE","white magic"]}`, owner.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
	}
	if got := decodeProject(t, rec).Tags; !slices.Equal(got, []string{"endgame", "cure", "white magic"}) {
		t.Errorf("tags = %v, want them tidied", got)
	}

	// Editing something else leaves them where they were.
	rec = doAuthed(t, h, http.MethodPatch, path, `{"job":"WHM"}`, owner.AccessToken)
	if got := decodeProject(t, rec).Tags; len(got) != 3 {
		t.Errorf("tags = %v, want them left alone by an edit that said nothing about them", got)
	}

	// A fork takes them with it.
	rec = doAuthed(t, h, http.MethodPost, path+"/fork", "", forker.AccessToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("fork: status = %d", rec.Code)
	}
	if got := decodeProject(t, rec).Tags; !slices.Equal(got, []string{"endgame", "cure", "white magic"}) {
		t.Errorf("fork tags = %v, want the source's", got)
	}

	// An empty list is how they are cleared.
	rec = doAuthed(t, h, http.MethodPatch, path, `{"tags":[]}`, owner.AccessToken)
	if got := decodeProject(t, rec).Tags; len(got) != 0 {
		t.Errorf("tags = %v, want them cleared", got)
	}

	// More than a handful, or one longer than a label, is refused.
	rec = doAuthed(t, h, http.MethodPatch, path,
		`{"tags":["1","2","3","4","5","6","7","8","9","10","11"]}`, owner.AccessToken)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("eleven tags: status = %d, want 400 (body %q)", rec.Code, rec.Body.String())
	}
	rec = doAuthed(t, h, http.MethodPatch, path,
		fmt.Sprintf(`{"tags":[%q]}`, strings.Repeat("x", 33)), owner.AccessToken)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("long tag: status = %d, want 400 (body %q)", rec.Code, rec.Body.String())
	}
}

// A tag is for finding things by, so a listing takes one — alongside whatever
// else it was already narrowing by, and however the tag was capitalized.
func TestListProjectsByTag(t *testing.T) {
	h, owner := registerTestUser(t, "tag-filter@example.com")
	stranger := registerUser(t, h, "tag-filter-reader@example.com")

	cures := createProject(t, h, owner.AccessToken, "Cures", `,"visibility":"public"`)
	nukes := createProject(t, h, owner.AccessToken, "Nukes", `,"visibility":"public"`)
	mine := createProject(t, h, owner.AccessToken, "Mine only", "")

	for _, tagged := range []struct {
		project api.Project
		tags    string
	}{
		{cures, `["Endgame","cure"]`},
		{nukes, `["endgame","nuke"]`},
		{mine, `["cure"]`},
	} {
		rec := doAuthed(t, h, http.MethodPatch, "/v1/projects/"+tagged.project.Id.String(),
			fmt.Sprintf(`{"tags":%s}`, tagged.tags), owner.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("tag %s: status = %d (body %q)", tagged.project.Name, rec.Code, rec.Body.String())
		}
	}

	names := func(page api.ProjectPage) []string {
		out := make([]string, 0, len(page.Items))
		for _, project := range page.Items {
			out = append(out, project.Name)
		}
		slices.Sort(out)
		return out
	}

	// Case is how it was written, not how it has to be asked for.
	rec := doAuthed(t, h, http.MethodGet, "/v1/projects?tag=ENDGAME", "", owner.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
	}
	if got := names(decodePage(t, rec)); !slices.Equal(got, []string{"Cures", "Nukes"}) {
		t.Errorf("tagged endgame = %v, want both public ones", got)
	}

	// Narrowing by tag narrows what was already visible, rather than widening
	// it: a stranger still sees only what was published.
	rec = doAuthed(t, h, http.MethodGet, "/v1/projects?tag=cure", "", stranger.AccessToken)
	if got := names(decodePage(t, rec)); !slices.Equal(got, []string{"Cures"}) {
		t.Errorf("tagged cure as a stranger = %v, want only the public one", got)
	}

	// And it stacks with the other filters.
	rec = doAuthed(t, h, http.MethodGet, "/v1/projects?tag=cure&visibility=private", "", owner.AccessToken)
	if got := names(decodePage(t, rec)); !slices.Equal(got, []string{"Mine only"}) {
		t.Errorf("tagged cure and private = %v, want the private one", got)
	}

	rec = doAuthed(t, h, http.MethodGet, "/v1/projects?tag=nothing-has-this", "", owner.AccessToken)
	if got := decodePage(t, rec).Items; len(got) != 0 {
		t.Errorf("tagged with something nobody used = %v, want nothing", got)
	}
}

// A version counts the saves an author has made: a project starts at one, each
// save moves it on, and what they said about it is kept with the number.
func TestRecordingSavesMovesTheVersionOn(t *testing.T) {
	h, owner := registerTestUser(t, "versions@example.com")
	stranger := registerUser(t, h, "version-stranger@example.com")

	project := createProject(t, h, owner.AccessToken, "Versioned", `,"visibility":"public"`)
	if project.Version != 1 {
		t.Fatalf("version = %d, want a new project to start at 1", project.Version)
	}

	path := "/v1/projects/" + project.Id.String() + "/versions"

	rec := doAuthed(t, h, http.MethodPost, path, `{"reason":"Reworked the midcast sets"}`, owner.AccessToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("record: status = %d, want 201 (body %q)", rec.Code, rec.Body.String())
	}
	var recorded api.ProjectVersion
	if err := json.Unmarshal(rec.Body.Bytes(), &recorded); err != nil {
		t.Fatalf("decode version: %v", err)
	}
	if recorded.Version != 2 {
		t.Errorf("version = %d, want 2", recorded.Version)
	}
	if recorded.Reason == nil || *recorded.Reason != "Reworked the midcast sets" {
		t.Errorf("reason = %v, want what was said about it", recorded.Reason)
	}

	// A save nobody had anything to say about is still a save, and records no
	// reason rather than an empty one.
	rec = doAuthed(t, h, http.MethodPost, path, `{"reason":"   "}`, owner.AccessToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("record: status = %d, want 201", rec.Code)
	}
	// A fresh value to decode into: an absent field leaves what was already
	// there, which would hide exactly what this is checking.
	var unexplained api.ProjectVersion
	if err := json.Unmarshal(rec.Body.Bytes(), &unexplained); err != nil {
		t.Fatalf("decode version: %v", err)
	}
	if unexplained.Version != 3 || unexplained.Reason != nil {
		t.Errorf("version = %d, reason = %v; want 3 and nothing", unexplained.Version, unexplained.Reason)
	}

	// The project reports where it has got to.
	rec = doAuthed(t, h, http.MethodGet, "/v1/projects/"+project.Id.String(), "", owner.AccessToken)
	if got := decodeProject(t, rec).Version; got != 3 {
		t.Errorf("project version = %d, want 3", got)
	}

	// The history reads newest first, and includes the version it started at.
	rec = doAuthed(t, h, http.MethodGet, path, "", stranger.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("history: status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
	}
	var history []api.ProjectVersion
	if err := json.Unmarshal(rec.Body.Bytes(), &history); err != nil {
		t.Fatalf("decode history: %v", err)
	}
	if len(history) != 3 {
		t.Fatalf("history holds %d entries, want 3", len(history))
	}
	if history[0].Version != 3 || history[1].Version != 2 || history[2].Version != 1 {
		t.Errorf("history = %d, %d, %d; want newest first", history[0].Version, history[1].Version,
			history[2].Version)
	}
	if history[1].Reason == nil || *history[1].Reason != "Reworked the midcast sets" {
		t.Errorf("the reason did not survive: %v", history[1].Reason)
	}

	// Saving is the owner's act.
	rec = doAuthed(t, h, http.MethodPost, path, `{"reason":"not mine to save"}`, stranger.AccessToken)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("stranger: status = %d, want 403 (body %q)", rec.Code, rec.Body.String())
	}
}

// A fork takes a version as well as a tree, and says which one afterwards.
func TestForkNotesTheVersionItWasTakenFrom(t *testing.T) {
	h, owner := registerTestUser(t, "fork-version@example.com")
	forker := registerUser(t, h, "fork-version-taker@example.com")

	source := createProject(t, h, owner.AccessToken, "Moving target", `,"visibility":"public"`)
	for range 2 {
		rec := doAuthed(t, h, http.MethodPost, "/v1/projects/"+source.Id.String()+"/versions", "", owner.AccessToken)
		if rec.Code != http.StatusCreated {
			t.Fatalf("record: status = %d", rec.Code)
		}
	}

	rec := doAuthed(t, h, http.MethodPost, "/v1/projects/"+source.Id.String()+"/fork", "", forker.AccessToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("fork: status = %d (body %q)", rec.Code, rec.Body.String())
	}
	fork := decodeProject(t, rec)

	if fork.Version != 1 {
		t.Errorf("fork version = %d, want a new project to start at 1", fork.Version)
	}
	if fork.ForkedFrom == nil || fork.ForkedFrom.Version != 3 {
		t.Fatalf("forked_from = %+v, want the source at version 3", fork.ForkedFrom)
	}

	// The source moving on afterwards does not change what was taken.
	rec = doAuthed(t, h, http.MethodPost, "/v1/projects/"+source.Id.String()+"/versions", "", owner.AccessToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("record: status = %d", rec.Code)
	}
	rec = doAuthed(t, h, http.MethodGet, "/v1/projects/"+fork.Id.String(), "", forker.AccessToken)
	if got := decodeProject(t, rec).ForkedFrom; got == nil || got.Version != 3 {
		t.Errorf("forked_from = %+v, want it still at version 3", got)
	}
}

func TestProjectCarriesItsAuthor(t *testing.T) {
	h, owner := registerTestUser(t, "author@example.com")
	reader := registerUser(t, h, "reader@example.com")

	project := createProject(t, h, owner.AccessToken, "Community BLM", `,"visibility":"public"`)
	if project.Owner.Username == nil || *project.Owner.Username != "author" {
		t.Errorf("owner.username = %v, want author", project.Owner.Username)
	}

	// The same when somebody else reads it, and in a listing.
	rec := doAuthed(t, h, http.MethodGet, "/v1/projects/"+project.Id.String(), "", reader.AccessToken)
	if got := decodeProject(t, rec).Owner; got.Username == nil || *got.Username != "author" {
		t.Errorf("owner.username as read by a stranger = %v, want author", got.Username)
	}

	rec = doAuthed(t, h, http.MethodGet, "/v1/projects?visibility=public", "", reader.AccessToken)
	page := decodePage(t, rec)
	if len(page.Items) != 1 {
		t.Fatalf("listed %d projects, want 1", len(page.Items))
	}
	if got := page.Items[0].Owner; got.Username == nil || *got.Username != "author" {
		t.Errorf("owner.username in a listing = %v, want author", got.Username)
	}
	if page.Items[0].Owner.Id != project.Owner.Id {
		t.Errorf("owner.id = %v, want %v", page.Items[0].Owner.Id, project.Owner.Id)
	}
}

func TestListProjects(t *testing.T) {
	h, owner := registerTestUser(t, "lister@example.com")
	stranger := registerUser(t, h, "other-lister@example.com")

	createProject(t, h, owner.AccessToken, "Mine private", "")
	createProject(t, h, owner.AccessToken, "Mine public", `,"visibility":"public"`)
	createProject(t, h, stranger.AccessToken, "Theirs private", "")
	createProject(t, h, stranger.AccessToken, "Theirs public", `,"visibility":"public"`)

	t.Run("shows own and public projects", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodGet, "/v1/projects", "", owner.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}

		names := map[string]bool{}
		for _, project := range decodePage(t, rec).Items {
			names[project.Name] = true
		}
		for _, want := range []string{"Mine private", "Mine public", "Theirs public"} {
			if !names[want] {
				t.Errorf("%q missing from the listing", want)
			}
		}
		if names["Theirs private"] {
			t.Error("another user's private project appeared in the listing")
		}
	})

	t.Run("owner=me restricts to the caller", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodGet, "/v1/projects?owner=me", "", owner.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		for _, project := range decodePage(t, rec).Items {
			if project.Name != "Mine private" && project.Name != "Mine public" {
				t.Errorf("%q is not the caller's project", project.Name)
			}
		}
	})

	t.Run("visibility filter narrows further", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodGet, "/v1/projects?visibility=public", "", owner.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		for _, project := range decodePage(t, rec).Items {
			if project.Visibility != api.Public {
				t.Errorf("%q is %q, want only public", project.Name, project.Visibility)
			}
		}
	})

	// Listing many trees would be wasteful and is never what a list needs.
	t.Run("omits the composition tree", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodGet, "/v1/projects", "", owner.AccessToken)
		for _, project := range decodePage(t, rec).Items {
			if project.Tree != nil {
				t.Errorf("%q carried a tree in the listing", project.Name)
			}
		}
	})
}

func TestListProjectsPaginates(t *testing.T) {
	h, tokens := registerTestUser(t, "pager@example.com")

	const total = 5
	for i := range total {
		createProject(t, h, tokens.AccessToken, fmt.Sprintf("Project %d", i), "")
	}

	seen := map[string]bool{}
	cursor := ""
	pages := 0

	for {
		target := "/v1/projects?owner=me&limit=2"
		if cursor != "" {
			target += "&cursor=" + cursor
		}

		rec := doAuthed(t, h, http.MethodGet, target, "", tokens.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("page %d: status = %d (body %q)", pages, rec.Code, rec.Body.String())
		}

		page := decodePage(t, rec)
		if len(page.Items) > 2 {
			t.Fatalf("page %d returned %d items, want at most 2", pages, len(page.Items))
		}
		for _, project := range page.Items {
			if seen[project.Id.String()] {
				t.Fatalf("%q appeared on two pages", project.Name)
			}
			seen[project.Id.String()] = true
		}

		pages++
		if pages > total {
			t.Fatal("paging did not terminate")
		}
		if page.NextCursor == nil {
			break
		}
		cursor = *page.NextCursor
	}

	if len(seen) != total {
		t.Errorf("saw %d projects across %d pages, want %d", len(seen), pages, total)
	}
}

func TestListProjectsRejectsGarbageCursor(t *testing.T) {
	h, tokens := registerTestUser(t, "cursor@example.com")

	rec := doAuthed(t, h, http.MethodGet, "/v1/projects?cursor=not-a-cursor", "", tokens.AccessToken)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", rec.Code, rec.Body.String())
	}
}

// Stars are per user and counted once: the button is a toggle, and the toggle
// reflects the caller's own star, not anyone else's.
// Browsing for something worth reading is a different question from what has
// been touched lately, so a listing can be ranked by stars — and paged in that
// order without repeating or losing a project.
func TestListProjectsRankedByStars(t *testing.T) {
	h, owner := registerTestUser(t, "ranked@example.com")
	fans := []api.AuthTokens{
		registerUser(t, h, "fan-one@example.com"),
		registerUser(t, h, "fan-two@example.com"),
		registerUser(t, h, "fan-three@example.com"),
	}

	// Three public projects, starred two, one, and none.
	popular := createProject(t, h, owner.AccessToken, "Popular", `,"visibility":"public"`)
	middling := createProject(t, h, owner.AccessToken, "Middling", `,"visibility":"public"`)
	ignored := createProject(t, h, owner.AccessToken, "Ignored", `,"visibility":"public"`)

	for _, fan := range fans[:2] {
		rec := doAuthed(t, h, http.MethodPut, "/v1/projects/"+popular.Id.String()+"/star", "", fan.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("star: status = %d", rec.Code)
		}
	}
	rec := doAuthed(t, h, http.MethodPut, "/v1/projects/"+middling.Id.String()+"/star", "", fans[2].AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("star: status = %d", rec.Code)
	}

	rec = doAuthed(t, h, http.MethodGet, "/v1/projects?visibility=public&sort=stars", "", fans[0].AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
	}

	page := decodePage(t, rec)
	if len(page.Items) != 3 {
		t.Fatalf("listed %d projects, want 3", len(page.Items))
	}
	if page.Items[0].Id != popular.Id || page.Items[1].Id != middling.Id || page.Items[2].Id != ignored.Id {
		t.Errorf("order = %q, %q, %q; want most starred first",
			page.Items[0].Name, page.Items[1].Name, page.Items[2].Name)
	}
	if page.Items[0].StarCount != 2 || page.Items[1].StarCount != 1 || page.Items[2].StarCount != 0 {
		t.Errorf("star counts = %d, %d, %d", page.Items[0].StarCount, page.Items[1].StarCount,
			page.Items[2].StarCount)
	}

	// One at a time, the ranking holds across pages: the cursor carries where
	// the last row ranked, not only when it was touched.
	seen := []string{}
	cursor := ""
	for range 3 {
		path := "/v1/projects?visibility=public&sort=stars&limit=1"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		rec = doAuthed(t, h, http.MethodGet, path, "", fans[0].AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("paged: status = %d (body %q)", rec.Code, rec.Body.String())
		}
		paged := decodePage(t, rec)
		if len(paged.Items) != 1 {
			t.Fatalf("page held %d projects, want 1", len(paged.Items))
		}
		seen = append(seen, paged.Items[0].Name)
		if paged.NextCursor == nil {
			break
		}
		cursor = *paged.NextCursor
	}
	if len(seen) != 3 || seen[0] != "Popular" || seen[1] != "Middling" || seen[2] != "Ignored" {
		t.Errorf("paged through %v, want the same order one page at a time", seen)
	}
}

// The default is unchanged: a listing nobody asked to rank is still what was
// touched most recently.
func TestListProjectsDefaultsToRecent(t *testing.T) {
	h, owner := registerTestUser(t, "default-order@example.com")
	fan := registerUser(t, h, "default-fan@example.com")

	older := createProject(t, h, owner.AccessToken, "Older", `,"visibility":"public"`)
	newer := createProject(t, h, owner.AccessToken, "Newer", `,"visibility":"public"`)

	rec := doAuthed(t, h, http.MethodPut, "/v1/projects/"+older.Id.String()+"/star", "", fan.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("star: status = %d", rec.Code)
	}

	rec = doAuthed(t, h, http.MethodGet, "/v1/projects?visibility=public", "", fan.AccessToken)
	page := decodePage(t, rec)
	if len(page.Items) != 2 || page.Items[0].Id != newer.Id {
		t.Errorf("first = %q, want the most recently updated despite the other's star", page.Items[0].Name)
	}
}

func TestStarProject(t *testing.T) {
	h, owner := registerTestUser(t, "star-owner@example.com")
	fan := registerUser(t, h, "star-fan@example.com")

	project := createProject(t, h, owner.AccessToken, "Popular BRD", `,"visibility":"public"`)
	star := "/v1/projects/" + project.Id.String() + "/star"

	if project.StarCount != 0 || project.ViewerHasStarred {
		t.Fatalf("a new project starts at %d stars (starred: %v), want 0 and false",
			project.StarCount, project.ViewerHasStarred)
	}

	t.Run("starring counts the caller once", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodPut, star, "", fan.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}

		stars := decodeStars(t, rec)
		if !stars.Starred || stars.StarCount != 1 {
			t.Fatalf("stars = %+v, want starred with a count of 1", stars)
		}
	})

	// The point of "once per user": a second star from the same account is not
	// a second star, and answering 200 lets a client retry without care.
	t.Run("starring again changes nothing", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodPut, star, "", fan.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}
		if stars := decodeStars(t, rec); stars.StarCount != 1 {
			t.Errorf("star_count = %d, want the same user's second star to be ignored", stars.StarCount)
		}
	})

	t.Run("another user adds to the count", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodPut, star, "", owner.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}
		if stars := decodeStars(t, rec); stars.StarCount != 2 {
			t.Errorf("star_count = %d, want 2", stars.StarCount)
		}
	})

	// Each viewer sees the same total but only their own star.
	t.Run("the project reports the count and the viewer's own star", func(t *testing.T) {
		for name, token := range map[string]string{"fan": fan.AccessToken, "owner": owner.AccessToken} {
			rec := doAuthed(t, h, http.MethodGet, "/v1/projects/"+project.Id.String(), "", token)
			fetched := decodeProject(t, rec)
			if fetched.StarCount != 2 || !fetched.ViewerHasStarred {
				t.Errorf("%s sees star_count = %d, viewer_has_starred = %v, want 2 and true",
					name, fetched.StarCount, fetched.ViewerHasStarred)
			}
		}

		stranger := registerUser(t, h, "star-stranger@example.com")
		rec := doAuthed(t, h, http.MethodGet, "/v1/projects/"+project.Id.String(), "", stranger.AccessToken)
		fetched := decodeProject(t, rec)
		if fetched.StarCount != 2 {
			t.Errorf("star_count = %d, want 2 for a viewer who has not starred", fetched.StarCount)
		}
		if fetched.ViewerHasStarred {
			t.Error("viewer_has_starred is true for someone else's star")
		}
	})

	t.Run("unstarring removes only the caller's star", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodDelete, star, "", fan.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}

		stars := decodeStars(t, rec)
		if stars.Starred || stars.StarCount != 1 {
			t.Fatalf("stars = %+v, want not starred with a count of 1", stars)
		}

		rec = doAuthed(t, h, http.MethodGet, "/v1/projects/"+project.Id.String(), "", fan.AccessToken)
		if fetched := decodeProject(t, rec); fetched.ViewerHasStarred {
			t.Error("viewer_has_starred survived unstarring")
		}
	})

	t.Run("unstarring what was never starred is not an error", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodDelete, star, "", fan.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}
		if stars := decodeStars(t, rec); stars.Starred || stars.StarCount != 1 {
			t.Errorf("stars = %+v, want the state to stand unchanged", stars)
		}
	})
}

// Starring your own project is allowed; it is a bookmark as much as a vote.
func TestStarOwnProject(t *testing.T) {
	h, tokens := registerTestUser(t, "self-star@example.com")
	project := createProject(t, h, tokens.AccessToken, "Mine", "")

	rec := doAuthed(t, h, http.MethodPut, "/v1/projects/"+project.Id.String()+"/star", "", tokens.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
	}
	if stars := decodeStars(t, rec); !stars.Starred || stars.StarCount != 1 {
		t.Errorf("stars = %+v, want starred with a count of 1", stars)
	}
}

// A project the caller cannot see cannot be starred, and the refusal must not
// distinguish "private" from "missing".
func TestStarRespectsVisibility(t *testing.T) {
	h, owner := registerTestUser(t, "star-private@example.com")
	stranger := registerUser(t, h, "star-outsider@example.com")

	project := createProject(t, h, owner.AccessToken, "Secret THF", "")

	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		rec := doAuthed(t, h, method, "/v1/projects/"+project.Id.String()+"/star", "", stranger.AccessToken)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404 (body %q)", method, rec.Code, rec.Body.String())
		}
	}

	rec := doAuthed(t, h, http.MethodPut,
		"/v1/projects/11111111-2222-3333-4444-555555555555/star", "", stranger.AccessToken)
	if rec.Code != http.StatusNotFound {
		t.Errorf("missing project: status = %d, want 404", rec.Code)
	}
}

// Star counts belong in a list view — that is where they are compared.
func TestListProjectsCarriesStars(t *testing.T) {
	h, owner := registerTestUser(t, "star-lister@example.com")
	fan := registerUser(t, h, "star-listers-fan@example.com")

	starred := createProject(t, h, owner.AccessToken, "Starred", `,"visibility":"public"`)
	createProject(t, h, owner.AccessToken, "Unstarred", `,"visibility":"public"`)

	rec := doAuthed(t, h, http.MethodPut, "/v1/projects/"+starred.Id.String()+"/star", "", fan.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("star: status = %d (body %q)", rec.Code, rec.Body.String())
	}

	rec = doAuthed(t, h, http.MethodGet, "/v1/projects?owner=me", "", owner.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: status = %d (body %q)", rec.Code, rec.Body.String())
	}

	for _, project := range decodePage(t, rec).Items {
		want := 0
		if project.Id == starred.Id {
			want = 1
		}
		if project.StarCount != want {
			t.Errorf("%q: star_count = %d, want %d", project.Name, project.StarCount, want)
		}
		// The owner starred nothing, however popular their projects are.
		if project.ViewerHasStarred {
			t.Errorf("%q: viewer_has_starred is true for a viewer who starred nothing", project.Name)
		}
	}
}

// The starred listing is the one place a user's own stars are enumerated.
func TestListStarredProjects(t *testing.T) {
	h, owner := registerTestUser(t, "starred-list-owner@example.com")
	fan := registerUser(t, h, "starred-list-fan@example.com")

	theirs := createProject(t, h, owner.AccessToken, "Theirs", `,"visibility":"public"`)
	createProject(t, h, owner.AccessToken, "Also theirs", `,"visibility":"public"`)
	mine := createProject(t, h, fan.AccessToken, "Mine", "")

	for _, id := range []string{theirs.Id.String(), mine.Id.String()} {
		if rec := doAuthed(t, h, http.MethodPut, "/v1/projects/"+id+"/star", "", fan.AccessToken); rec.Code != http.StatusOK {
			t.Fatalf("star %s: status = %d (body %q)", id, rec.Code, rec.Body.String())
		}
	}

	names := func(t *testing.T, token, target string) map[string]bool {
		t.Helper()

		rec := doAuthed(t, h, http.MethodGet, target, "", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200 (body %q)", target, rec.Code, rec.Body.String())
		}

		found := map[string]bool{}
		for _, project := range decodePage(t, rec).Items {
			found[project.Name] = true
			if !project.ViewerHasStarred {
				t.Errorf("%q is in the starred listing with viewer_has_starred false", project.Name)
			}
		}
		return found
	}

	t.Run("lists what the caller starred, whoever owns it", func(t *testing.T) {
		found := names(t, fan.AccessToken, "/v1/projects?starred=me")
		for _, want := range []string{"Theirs", "Mine"} {
			if !found[want] {
				t.Errorf("%q missing from the starred listing", want)
			}
		}
		if found["Also theirs"] {
			t.Error("an unstarred project appeared in the starred listing")
		}
	})

	// Stars are personal: the owner of a starred project has not starred it.
	t.Run("another user's stars are not the caller's", func(t *testing.T) {
		if found := names(t, owner.AccessToken, "/v1/projects?starred=me"); len(found) != 0 {
			t.Errorf("listing = %v, want nothing for a user who starred nothing", found)
		}
	})

	t.Run("filters combine", func(t *testing.T) {
		found := names(t, fan.AccessToken, "/v1/projects?starred=me&owner=me")
		if found["Theirs"] {
			t.Error("owner=me did not narrow the starred listing")
		}
		if !found["Mine"] {
			t.Error("the caller's own starred project is missing")
		}
	})

	t.Run("unstarring removes it", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodDelete, "/v1/projects/"+theirs.Id.String()+"/star", "", fan.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("unstar: status = %d (body %q)", rec.Code, rec.Body.String())
		}
		if found := names(t, fan.AccessToken, "/v1/projects?starred=me"); found["Theirs"] {
			t.Error("an unstarred project stayed in the starred listing")
		}
	})
}

// Only the caller's own stars can be listed, so the parameter takes one value
// and the spec turns anything else away at the edge.
func TestListProjectsRejectsForeignStarredFilter(t *testing.T) {
	h, tokens := registerTestUser(t, "starred-filter@example.com")

	rec := doAuthed(t, h, http.MethodGet, "/v1/projects?starred=everyone", "", tokens.AccessToken)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", rec.Code, rec.Body.String())
	}
}

// A fork inherits the tree, not the reputation.
func TestForkStartsWithoutStars(t *testing.T) {
	h, owner := registerTestUser(t, "star-fork-source@example.com")
	forker := registerUser(t, h, "star-forker@example.com")

	source := createProject(t, h, owner.AccessToken, "Admired", `,"visibility":"public"`)
	if rec := doAuthed(t, h, http.MethodPut, "/v1/projects/"+source.Id.String()+"/star", "", forker.AccessToken); rec.Code != http.StatusOK {
		t.Fatalf("star: status = %d (body %q)", rec.Code, rec.Body.String())
	}

	rec := doAuthed(t, h, http.MethodPost, "/v1/projects/"+source.Id.String()+"/fork", "", forker.AccessToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("fork: status = %d, want 201 (body %q)", rec.Code, rec.Body.String())
	}

	fork := decodeProject(t, rec)
	if fork.StarCount != 0 || fork.ViewerHasStarred {
		t.Errorf("fork has star_count = %d, viewer_has_starred = %v, want 0 and false",
			fork.StarCount, fork.ViewerHasStarred)
	}
}

func TestProjectEndpointsRequireAuthentication(t *testing.T) {
	h := newTestServer(t)
	id := "00000000-0000-0000-0000-000000000000"

	calls := []struct {
		method string
		target string
		body   string
	}{
		{http.MethodGet, "/v1/projects", ""},
		{http.MethodPost, "/v1/projects", fmt.Sprintf(`{"name":"x","framework":%s}`, snugswap)},
		{http.MethodGet, "/v1/projects/" + id, ""},
		{http.MethodPatch, "/v1/projects/" + id, `{"name":"x"}`},
		{http.MethodDelete, "/v1/projects/" + id, ""},
		{http.MethodPost, "/v1/projects/" + id + "/fork", ""},
		{http.MethodPut, "/v1/projects/" + id + "/star", ""},
		{http.MethodDelete, "/v1/projects/" + id + "/star", ""},
	}

	for _, call := range calls {
		rec := do(t, h, call.method, call.target, call.body)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status = %d, want 401", call.method, call.target, rec.Code)
		}
	}
}

func TestMissingProjectIsNotFound(t *testing.T) {
	h, tokens := registerTestUser(t, "missing@example.com")

	rec := doAuthed(t, h, http.MethodGet,
		"/v1/projects/11111111-2222-3333-4444-555555555555", "", tokens.AccessToken)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body %q)", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != api.CodeNotFound {
		t.Errorf("code = %q, want %q", got, api.CodeNotFound)
	}
}
