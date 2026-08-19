package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/danielkrainas/gearswaplab/backend/internal/api"
)

// cureSet is a gearset body with an augmented item in it, so the round trip
// through the stored document is exercised rather than assumed.
const cureSet = `{
	"name":"cure",
	"description":"Cure potency",
	"tags":["healing"],
	"slots":{
		"head":{"name":"Vanya Hood"},
		"body":{"name":"Councilor's Garb","augments":["Path: A","Cure potency +5%"]}
	}
}`

func decodeGearset(t *testing.T, rec *httptest.ResponseRecorder) api.NamedGearset {
	t.Helper()

	var gearset api.NamedGearset
	if err := json.Unmarshal(rec.Body.Bytes(), &gearset); err != nil {
		t.Fatalf("decode gearset from %q: %v", rec.Body.String(), err)
	}
	return gearset
}

func decodeGearsets(t *testing.T, rec *httptest.ResponseRecorder) []api.NamedGearset {
	t.Helper()

	var found []api.NamedGearset
	if err := json.Unmarshal(rec.Body.Bytes(), &found); err != nil {
		t.Fatalf("decode gearsets from %q: %v", rec.Body.String(), err)
	}
	return found
}

func decodeGearsetPage(t *testing.T, rec *httptest.ResponseRecorder) api.NamedGearsetPage {
	t.Helper()

	var page api.NamedGearsetPage
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode page from %q: %v", rec.Body.String(), err)
	}
	return page
}

func TestProjectGearsets(t *testing.T) {
	h, tokens := registerTestUser(t, "gearsets-owner@example.com")
	project := createProject(t, h, tokens.AccessToken, "WHM", "")
	path := "/v1/projects/" + project.Id.String() + "/gearsets"

	rec := doAuthed(t, h, http.MethodPost, path, cureSet, tokens.AccessToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: status = %d, want 201 (body %q)", rec.Code, rec.Body.String())
	}

	created := decodeGearset(t, rec)
	if created.Scope != api.NamedGearsetScopeProject {
		t.Errorf("scope = %q, want project", created.Scope)
	}
	if created.ProjectId == nil || *created.ProjectId != project.Id {
		t.Errorf("project_id = %v, want %v", created.ProjectId, project.Id)
	}
	if created.OwnerId != project.Owner.Id {
		t.Errorf("owner_id = %v, want the project's owner", created.OwnerId)
	}

	t.Run("gear survives the round trip", func(t *testing.T) {
		body, ok := created.Slots["body"]
		if !ok {
			t.Fatalf("slots = %+v, want a body slot", created.Slots)
		}
		if body.Name != "Councilor's Garb" {
			t.Errorf("body = %q", body.Name)
		}
		if body.Augments == nil || len(*body.Augments) != 2 || (*body.Augments)[0] != "Path: A" {
			t.Errorf("augments = %v, want both, in order", body.Augments)
		}
	})

	t.Run("it appears in the project's list", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodGet, path, "", tokens.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}

		found := decodeGearsets(t, rec)
		if len(found) != 1 || found[0].Name != "cure" {
			t.Fatalf("gearsets = %+v", found)
		}
		if found[0].Tags == nil || (*found[0].Tags)[0] != "healing" {
			t.Errorf("tags = %v, want them stored", found[0].Tags)
		}
	})

	// The name is how the composition tree refers to the set, so a project
	// cannot hold two of them.
	t.Run("names are unique within the project", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodPost, path,
			`{"name":"CURE","slots":{"head":{"name":"Another Hat"}}}`, tokens.AccessToken)
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409 (body %q)", rec.Code, rec.Body.String())
		}
		if got := decodeError(t, rec).Code; got != api.CodeConflict {
			t.Errorf("code = %q, want %q", got, api.CodeConflict)
		}
	})

	t.Run("the same name is free in another project", func(t *testing.T) {
		other := createProject(t, h, tokens.AccessToken, "BLM", "")
		rec := doAuthed(t, h, http.MethodPost, "/v1/projects/"+other.Id.String()+"/gearsets",
			`{"name":"cure","slots":{"head":{"name":"Vanya Hood"}}}`, tokens.AccessToken)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201 (body %q)", rec.Code, rec.Body.String())
		}
	})

	t.Run("editing writes the whole set", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodPatch, "/v1/gearsets/"+created.Id.String(),
			`{"name":"cure","slots":{"head":{"name":"Vanya Hood"}}}`, tokens.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}

		updated := decodeGearset(t, rec)
		if len(updated.Slots) != 1 {
			t.Errorf("slots = %+v, want the set replaced rather than merged", updated.Slots)
		}
		// A set edited down to no description has none, rather than keeping
		// the old one: this is the set's new state, not a patch.
		if updated.Description != nil {
			t.Errorf("description = %v, want it cleared", updated.Description)
		}
	})

	t.Run("deleting removes it", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodDelete, "/v1/gearsets/"+created.Id.String(), "", tokens.AccessToken)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204 (body %q)", rec.Code, rec.Body.String())
		}

		rec = doAuthed(t, h, http.MethodGet, "/v1/gearsets/"+created.Id.String(), "", tokens.AccessToken)
		if rec.Code != http.StatusNotFound {
			t.Errorf("get after delete: status = %d, want 404", rec.Code)
		}
	})
}

func TestLibraryGearsets(t *testing.T) {
	h, tokens := registerTestUser(t, "library-owner@example.com")
	stranger := registerUser(t, h, "library-stranger@example.com")

	rec := doAuthed(t, h, http.MethodPost, "/v1/gearsets", cureSet, tokens.AccessToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: status = %d, want 201 (body %q)", rec.Code, rec.Body.String())
	}

	created := decodeGearset(t, rec)
	if created.Scope != api.NamedGearsetScopeLibrary {
		t.Errorf("scope = %q, want library", created.Scope)
	}
	if created.ProjectId != nil {
		t.Errorf("project_id = %v, want none for a library set", created.ProjectId)
	}

	t.Run("the library lists the caller's own sets", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodGet, "/v1/gearsets", "", tokens.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}
		if items := decodeGearsetPage(t, rec).Items; len(items) != 1 || items[0].Name != "cure" {
			t.Fatalf("items = %+v", items)
		}
	})

	// A library set is private to its owner, so another account sees neither
	// the listing nor the set itself.
	t.Run("and nobody else's", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodGet, "/v1/gearsets", "", stranger.AccessToken)
		if items := decodeGearsetPage(t, rec).Items; len(items) != 0 {
			t.Errorf("items = %+v, want an empty library", items)
		}

		rec = doAuthed(t, h, http.MethodGet, "/v1/gearsets/"+created.Id.String(), "", stranger.AccessToken)
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("tags narrow the listing", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodPost, "/v1/gearsets",
			`{"name":"nuking","tags":["magic"],"slots":{"head":{"name":"Wicce Petasos"}}}`, tokens.AccessToken)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d (body %q)", rec.Code, rec.Body.String())
		}

		rec = doAuthed(t, h, http.MethodGet, "/v1/gearsets?tag=magic", "", tokens.AccessToken)
		items := decodeGearsetPage(t, rec).Items
		if len(items) != 1 || items[0].Name != "nuking" {
			t.Fatalf("items = %+v, want only the tagged set", items)
		}
	})

	t.Run("names are unique within the library", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodPost, "/v1/gearsets",
			`{"name":"Cure","slots":{"head":{"name":"Vanya Hood"}}}`, tokens.AccessToken)
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409 (body %q)", rec.Code, rec.Body.String())
		}
	})

	// One account's library name says nothing about another's.
	t.Run("but not across accounts", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodPost, "/v1/gearsets",
			`{"name":"cure","slots":{"head":{"name":"Vanya Hood"}}}`, stranger.AccessToken)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201 (body %q)", rec.Code, rec.Body.String())
		}
	})
}

func TestLibraryGearsetsPaginate(t *testing.T) {
	h, tokens := registerTestUser(t, "library-pager@example.com")

	const total = 5
	for i := range total {
		body := fmt.Sprintf(`{"name":"set %d","slots":{"head":{"name":"Hat"}}}`, i)
		if rec := doAuthed(t, h, http.MethodPost, "/v1/gearsets", body, tokens.AccessToken); rec.Code != http.StatusCreated {
			t.Fatalf("seed %d: status = %d (body %q)", i, rec.Code, rec.Body.String())
		}
	}

	seen := map[string]bool{}
	cursor := ""

	for page := 0; ; page++ {
		if page > total {
			t.Fatal("paging did not terminate")
		}

		target := "/v1/gearsets?limit=2"
		if cursor != "" {
			target += "&cursor=" + cursor
		}

		rec := doAuthed(t, h, http.MethodGet, target, "", tokens.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("page %d: status = %d (body %q)", page, rec.Code, rec.Body.String())
		}

		body := decodeGearsetPage(t, rec)
		for _, gearset := range body.Items {
			if seen[gearset.Id.String()] {
				t.Fatalf("%q appeared on two pages", gearset.Name)
			}
			seen[gearset.Id.String()] = true
		}
		if body.NextCursor == nil {
			break
		}
		cursor = *body.NextCursor
	}

	if len(seen) != total {
		t.Errorf("saw %d gearsets, want %d", len(seen), total)
	}
}

// Job-scoped gearsets follow their project: readable with it, writable only by
// its owner, and invisible when it is.
func TestProjectGearsetsFollowProjectVisibility(t *testing.T) {
	h, owner := registerTestUser(t, "gearset-visibility@example.com")
	stranger := registerUser(t, h, "gearset-stranger@example.com")

	public := createProject(t, h, owner.AccessToken, "Public", `,"visibility":"public"`)
	private := createProject(t, h, owner.AccessToken, "Private", "")

	rec := doAuthed(t, h, http.MethodPost, "/v1/projects/"+public.Id.String()+"/gearsets",
		cureSet, owner.AccessToken)
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed: status = %d (body %q)", rec.Code, rec.Body.String())
	}
	shared := decodeGearset(t, rec)

	t.Run("readable through a public project", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodGet, "/v1/projects/"+public.Id.String()+"/gearsets", "", stranger.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("list: status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}
		if found := decodeGearsets(t, rec); len(found) != 1 {
			t.Errorf("gearsets = %+v, want the project's set", found)
		}

		rec = doAuthed(t, h, http.MethodGet, "/v1/gearsets/"+shared.Id.String(), "", stranger.AccessToken)
		if rec.Code != http.StatusOK {
			t.Errorf("get: status = %d, want 200", rec.Code)
		}
	})

	// Visible is not editable: a reader can see it, so 403 hides nothing.
	t.Run("but only the owner changes it", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodPatch, "/v1/gearsets/"+shared.Id.String(),
			`{"name":"stolen","slots":{}}`, stranger.AccessToken)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("patch: status = %d, want 403 (body %q)", rec.Code, rec.Body.String())
		}

		rec = doAuthed(t, h, http.MethodDelete, "/v1/gearsets/"+shared.Id.String(), "", stranger.AccessToken)
		if rec.Code != http.StatusForbidden {
			t.Errorf("delete: status = %d, want 403", rec.Code)
		}

		rec = doAuthed(t, h, http.MethodPost, "/v1/projects/"+public.Id.String()+"/gearsets",
			`{"name":"theirs","slots":{}}`, stranger.AccessToken)
		if rec.Code != http.StatusForbidden {
			t.Errorf("create: status = %d, want 403", rec.Code)
		}
	})

	t.Run("a private project's gearsets are not there at all", func(t *testing.T) {
		for name, call := range map[string]struct {
			method string
			body   string
		}{
			"list":   {http.MethodGet, ""},
			"create": {http.MethodPost, `{"name":"x","slots":{}}`},
		} {
			rec := doAuthed(t, h, call.method, "/v1/projects/"+private.Id.String()+"/gearsets",
				call.body, stranger.AccessToken)
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s: status = %d, want 404 (body %q)", name, rec.Code, rec.Body.String())
			}
		}
	})
}

func TestGearsetsRejectBadInput(t *testing.T) {
	h, tokens := registerTestUser(t, "gearset-input@example.com")

	cases := map[string]string{
		"blank name":     `{"name":"   ","slots":{}}`,
		"blank item":     `{"name":"set","slots":{"head":{"name":"  "}}}`,
		"item is a name": `{"name":"set","slots":{"head":"Vanya Hood"}}`,
	}

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			rec := doAuthed(t, h, http.MethodPost, "/v1/gearsets", body, tokens.AccessToken)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body %q)", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestGearsetEndpointsRequireAuthentication(t *testing.T) {
	h := newTestServer(t)
	id := "00000000-0000-0000-0000-000000000000"

	calls := []struct {
		method string
		target string
		body   string
	}{
		{http.MethodGet, "/v1/gearsets", ""},
		{http.MethodPost, "/v1/gearsets", `{"name":"x","slots":{}}`},
		{http.MethodGet, "/v1/gearsets/" + id, ""},
		{http.MethodPatch, "/v1/gearsets/" + id, `{"name":"x","slots":{}}`},
		{http.MethodDelete, "/v1/gearsets/" + id, ""},
		{http.MethodGet, "/v1/projects/" + id + "/gearsets", ""},
		{http.MethodPost, "/v1/projects/" + id + "/gearsets", `{"name":"x","slots":{}}`},
	}

	for _, call := range calls {
		rec := do(t, h, call.method, call.target, call.body)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status = %d, want 401", call.method, call.target, rec.Code)
		}
	}
}
