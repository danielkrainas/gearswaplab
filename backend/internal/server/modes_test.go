package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/danielkrainas/gearswaplab/backend/internal/api"
)

func decodeModes(t *testing.T, rec *httptest.ResponseRecorder) []api.Mode {
	t.Helper()

	var modes []api.Mode
	if err := json.Unmarshal(rec.Body.Bytes(), &modes); err != nil {
		t.Fatalf("decode modes from %q: %v", rec.Body.String(), err)
	}
	return modes
}

const idleAndWeaponSkillModes = `[
	{"name":"IdleMode","kind":"cycle","values":["Normal","DT"],"initial_value":"Normal",
	 "shortcut":"^f1","gearset_mappings":{"Normal":"idle","DT":"idle_dt"}},
	{"name":"WSMode","kind":"boolean","initial_value":"false","description":"Weapon skill gear"}
]`

func TestReplaceProjectModes(t *testing.T) {
	h, tokens := registerTestUser(t, "modes-owner@example.com")
	project := createProject(t, h, tokens.AccessToken, "WHM", "")
	path := "/v1/projects/" + project.Id.String() + "/modes"

	t.Run("a new project has none", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodGet, path, "", tokens.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}
		if modes := decodeModes(t, rec); len(modes) != 0 {
			t.Errorf("modes = %+v, want none", modes)
		}
	})

	t.Run("the list is written whole", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodPut, path, idleAndWeaponSkillModes, tokens.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}

		modes := decodeModes(t, rec)
		if len(modes) != 2 {
			t.Fatalf("stored %d modes, want 2", len(modes))
		}
		// Order is the order sent: the editor's list is what comes back.
		if modes[0].Name != "IdleMode" || modes[1].Name != "WSMode" {
			t.Errorf("modes came back as %q, %q", modes[0].Name, modes[1].Name)
		}
		if modes[0].InitialValue == nil || *modes[0].InitialValue != "Normal" {
			t.Errorf("initial_value = %v, want Normal", modes[0].InitialValue)
		}
		if modes[1].Description == nil || *modes[1].Description != "Weapon skill gear" {
			t.Errorf("description = %v, want it stored", modes[1].Description)
		}
		// A boolean mode's values are the framework's, not the project's, so
		// it comes back with an empty list rather than a missing field.
		if modes[1].Values == nil || len(*modes[1].Values) != 0 {
			t.Errorf("values = %v, want an empty list for a boolean mode", modes[1].Values)
		}

		// The key it is bound to, and the gear each value wears.
		if modes[0].Shortcut == nil || *modes[0].Shortcut != "^f1" {
			t.Errorf("shortcut = %v, want ^f1", modes[0].Shortcut)
		}
		if modes[0].GearsetMappings == nil || (*modes[0].GearsetMappings)["DT"] != "idle_dt" {
			t.Errorf("gearset_mappings = %v, want DT mapped to idle_dt", modes[0].GearsetMappings)
		}
		if modes[1].GearsetMappings == nil || len(*modes[1].GearsetMappings) != 0 {
			t.Errorf("gearset_mappings = %v, want an empty map", modes[1].GearsetMappings)
		}
	})

	t.Run("reading them back gives the same list", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodGet, path, "", tokens.AccessToken)
		modes := decodeModes(t, rec)
		if len(modes) != 2 || modes[0].Name != "IdleMode" {
			t.Fatalf("modes = %+v", modes)
		}
		if modes[0].Values == nil || len(*modes[0].Values) != 2 || (*modes[0].Values)[0] != "Normal" {
			t.Errorf("values = %v, want them in order", modes[0].Values)
		}
	})

	// Replacing means replacing: what is not in the new list is gone.
	t.Run("a shorter list drops the rest", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodPut, path,
			`[{"name":"IdleMode","kind":"cycle","values":["Normal"]}]`, tokens.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}

		modes := decodeModes(t, rec)
		if len(modes) != 1 || modes[0].Name != "IdleMode" {
			t.Fatalf("modes = %+v, want only IdleMode", modes)
		}
	})

	t.Run("an empty list clears them", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodPut, path, `[]`, tokens.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}
		if modes := decodeModes(t, rec); len(modes) != 0 {
			t.Errorf("modes = %+v, want none", modes)
		}
	})
}

func TestReplaceProjectModesRejectsBadInput(t *testing.T) {
	h, tokens := registerTestUser(t, "modes-input@example.com")
	project := createProject(t, h, tokens.AccessToken, "BLM", "")
	path := "/v1/projects/" + project.Id.String() + "/modes"

	cases := map[string]string{
		// The tree refers to modes by name, so a repeat makes a branch ambiguous.
		"duplicate names": `[
			{"name":"IdleMode","kind":"cycle","values":["Normal"]},
			{"name":"idlemode","kind":"cycle","values":["DT"]}
		]`,
		"blank name":      `[{"name":"   ","kind":"cycle","values":["Normal"]}]`,
		"blank value":     `[{"name":"IdleMode","kind":"cycle","values":["  "]}]`,
		"repeated value":  `[{"name":"IdleMode","kind":"cycle","values":["DT","dt"]}]`,
		"cycle of none":   `[{"name":"IdleMode","kind":"cycle","values":[]}]`,
		"cycle with none": `[{"name":"IdleMode","kind":"cycle"}]`,
		// A boolean mode is flipped between true and false; values of its own
		// would be values it can never hold.
		"boolean with values":   `[{"name":"WSMode","kind":"boolean","values":["off","on"]}]`,
		"boolean starting at x": `[{"name":"WSMode","kind":"boolean","initial_value":"maybe"}]`,
		"initial not a value":   `[{"name":"IdleMode","kind":"cycle","values":["Normal"],"initial_value":"DT"}]`,
		// A key binds to one command, so two modes cannot claim it.
		"one key, two modes": `[
			{"name":"IdleMode","kind":"cycle","values":["Normal"],"shortcut":"^f1"},
			{"name":"WSMode","kind":"boolean","shortcut":"^F1"}
		]`,
		"a shortcut that is a phrase": `[{"name":"IdleMode","kind":"boolean","shortcut":"ctrl f1"}]`,
		// Gear for a value the mode never holds is gear that never gets worn.
		"gear for a value it lacks": `[
			{"name":"IdleMode","kind":"cycle","values":["Normal"],"gearset_mappings":{"DT":"idle_dt"}}
		]`,
		"gear mapped to nothing": `[
			{"name":"IdleMode","kind":"cycle","values":["Normal"],"gearset_mappings":{"Normal":"  "}}
		]`,
		"unknown kind":          `[{"name":"IdleMode","kind":"toggle","values":["Normal"]}]`,
		"not even a mode":       `[{"kind":"cycle","values":["Normal"]}]`,
		"the list is not a set": `{"name":"IdleMode","kind":"cycle","values":["Normal"]}`,
	}

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			rec := doAuthed(t, h, http.MethodPut, path, body, tokens.AccessToken)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body %q)", rec.Code, rec.Body.String())
			}
			if got := decodeError(t, rec).Code; got != api.CodeBadRequest {
				t.Errorf("code = %q, want %q", got, api.CodeBadRequest)
			}
		})
	}

	// A rejected list leaves the stored one alone.
	rec := doAuthed(t, h, http.MethodGet, path, "", tokens.AccessToken)
	if modes := decodeModes(t, rec); len(modes) != 0 {
		t.Errorf("modes = %+v, want a rejected write to have stored nothing", modes)
	}
}

// Modes follow the project's rules: readable by anyone who can read it,
// writable only by its owner, invisible when the project is.
func TestProjectModesFollowProjectVisibility(t *testing.T) {
	h, owner := registerTestUser(t, "modes-visibility@example.com")
	stranger := registerUser(t, h, "modes-stranger@example.com")

	public := createProject(t, h, owner.AccessToken, "Public", `,"visibility":"public"`)
	private := createProject(t, h, owner.AccessToken, "Private", "")

	if rec := doAuthed(t, h, http.MethodPut, "/v1/projects/"+public.Id.String()+"/modes",
		idleAndWeaponSkillModes, owner.AccessToken); rec.Code != http.StatusOK {
		t.Fatalf("seed modes: status = %d (body %q)", rec.Code, rec.Body.String())
	}

	t.Run("a public project's modes are readable", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodGet, "/v1/projects/"+public.Id.String()+"/modes", "", stranger.AccessToken)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}
		if modes := decodeModes(t, rec); len(modes) != 2 {
			t.Errorf("modes = %+v, want both", modes)
		}
	})

	t.Run("but not writable", func(t *testing.T) {
		rec := doAuthed(t, h, http.MethodPut, "/v1/projects/"+public.Id.String()+"/modes",
			`[]`, stranger.AccessToken)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403 (body %q)", rec.Code, rec.Body.String())
		}
	})

	t.Run("a private project's modes are not even there", func(t *testing.T) {
		for _, call := range []struct {
			method string
			body   string
		}{{http.MethodGet, ""}, {http.MethodPut, `[]`}} {
			rec := doAuthed(t, h, call.method, "/v1/projects/"+private.Id.String()+"/modes",
				call.body, stranger.AccessToken)
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s: status = %d, want 404 (body %q)", call.method, rec.Code, rec.Body.String())
			}
		}
	})
}

func TestProjectModesRequireAuthentication(t *testing.T) {
	h := newTestServer(t)
	path := fmt.Sprintf("/v1/projects/%s/modes", "00000000-0000-0000-0000-000000000000")

	for _, call := range []struct {
		method string
		body   string
	}{{http.MethodGet, ""}, {http.MethodPut, `[]`}} {
		rec := do(t, h, call.method, path, call.body)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: status = %d, want 401", call.method, rec.Code)
		}
	}
}
