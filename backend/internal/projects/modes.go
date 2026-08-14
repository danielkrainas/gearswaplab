package projects

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/danielkrainas/gearswaplab/backend/internal/store"
)

// Errors the mode half of the service reports.
var (
	// ErrInvalidMode means a mode in the list is not one this API can store.
	ErrInvalidMode = errors.New("projects: invalid mode")
	// ErrDuplicateMode means two modes in one list share a name. The tree
	// refers to modes by name, so a repeat makes a branch ambiguous.
	ErrDuplicateMode = errors.New("projects: duplicate mode name")
)

// Bounds on a mode, chosen to be generous for a name a player types in game.
const (
	MaxModeNameLength   = 64
	MaxModeValueLength  = 64
	MaxModeValues       = 32
	MaxModesPerProject  = 64
	MaxShortcutLength   = 32
	MaxGearsetRefLength = 120
)

// ModeInput is one mode as a caller sent it.
type ModeInput struct {
	Name            string
	Description     *string
	Kind            store.ModeKind
	Values          []string
	InitialValue    *string
	Shortcut        *string
	GearsetMappings map[string]string
}

// Modes returns a project's modes, for anyone who can read the project.
func (s *Service) Modes(ctx context.Context, viewerID, projectID uuid.UUID) ([]store.Mode, error) {
	if err := s.RequireVisible(ctx, viewerID, projectID); err != nil {
		return nil, err
	}
	return s.store.ProjectModes(ctx, projectID)
}

// ReplaceModes writes the whole mode list of a project the caller owns.
//
// The list is validated as a whole before anything is written, because it is
// stored as a whole: a list with one bad mode in it leaves the stored modes
// untouched rather than half replaced.
func (s *Service) ReplaceModes(ctx context.Context, viewerID, projectID uuid.UUID, in []ModeInput) ([]store.Mode, error) {
	if err := s.RequireOwner(ctx, viewerID, projectID); err != nil {
		return nil, err
	}

	if len(in) > MaxModesPerProject {
		return nil, fmt.Errorf("%w: a project may hold %d modes", ErrInvalidMode, MaxModesPerProject)
	}

	modes := make([]store.NewMode, 0, len(in))
	seenNames := map[string]bool{}
	seenShortcuts := map[string]bool{}

	for _, mode := range in {
		normalized, err := normalizeMode(mode)
		if err != nil {
			return nil, err
		}

		folded := strings.ToLower(normalized.Name)
		if seenNames[folded] {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateMode, normalized.Name)
		}
		seenNames[folded] = true

		// A key binds to one command, so the second mode claiming it would
		// quietly take the first one's binding away.
		if normalized.Shortcut != nil {
			shortcut := strings.ToLower(*normalized.Shortcut)
			if seenShortcuts[shortcut] {
				return nil, fmt.Errorf("%w: %s is bound to more than one mode",
					ErrDuplicateMode, *normalized.Shortcut)
			}
			seenShortcuts[shortcut] = true
		}

		modes = append(modes, *normalized)
	}

	stored, err := s.store.ReplaceProjectModes(ctx, projectID, modes)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, ErrNotFound
	case errors.Is(err, store.ErrNameTaken):
		return nil, ErrDuplicateMode
	case err != nil:
		return nil, err
	}
	return stored, nil
}

func normalizeMode(in ModeInput) (*store.NewMode, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > MaxModeNameLength {
		return nil, fmt.Errorf("%w: a mode name is 1 to %d characters", ErrInvalidMode, MaxModeNameLength)
	}
	if !in.Kind.Valid() {
		return nil, fmt.Errorf("%w: %s has an unknown kind %q", ErrInvalidMode, name, in.Kind)
	}

	mode := &store.NewMode{
		Name:        name,
		Description: trimOptional(in.Description),
		Kind:        in.Kind,
		Values:      []string{},
	}

	if in.Kind == store.ModeKindCycle {
		values, err := normalizeModeValues(name, in.Values)
		if err != nil {
			return nil, err
		}
		mode.Values = values
	} else if len(in.Values) > 0 {
		// A boolean mode is flipped between true and false. Values of its own
		// would be values it can never hold.
		return nil, fmt.Errorf("%w: the boolean mode %s carries no values of its own", ErrInvalidMode, name)
	}

	if initial := trimOptional(in.InitialValue); initial != nil {
		if err := checkInitialValue(name, mode.Kind, mode.Values, *initial); err != nil {
			return nil, err
		}
		mode.InitialValue = initial
	}

	if shortcut := trimOptional(in.Shortcut); shortcut != nil {
		// A binding is one key, in Windower's spelling: `^f1`, `!p`. A phrase
		// with a space in it is not a key.
		if len(*shortcut) > MaxShortcutLength || strings.ContainsAny(*shortcut, " \t") {
			return nil, fmt.Errorf("%w: %s has a shortcut that is not a single key", ErrInvalidMode, name)
		}
		mode.Shortcut = shortcut
	}

	mappings, err := normalizeMappings(name, mode.Kind, mode.Values, in.GearsetMappings)
	if err != nil {
		return nil, err
	}
	mode.GearsetMappings = mappings

	return mode, nil
}

// normalizeMappings checks the gear a mode wears per value. A mapping for a
// value the mode can never hold is gear that never gets worn, which is a
// mistake worth catching here rather than in game.
func normalizeMappings(name string, kind store.ModeKind, values []string, raw map[string]string) (map[string]string, error) {
	mappings := map[string]string{}

	for value, gearset := range raw {
		key := strings.TrimSpace(value)
		reference := strings.TrimSpace(gearset)

		if reference == "" || len(reference) > MaxGearsetRefLength {
			return nil, fmt.Errorf("%w: %s maps %q to a gear set name of 1 to %d characters",
				ErrInvalidMode, name, key, MaxGearsetRefLength)
		}
		if err := checkInitialValue(name, kind, values, key); err != nil {
			return nil, fmt.Errorf("%w: %s has gear for %q, which it never holds",
				ErrInvalidMode, name, key)
		}
		mappings[key] = reference
	}
	return mappings, nil
}

// checkInitialValue rejects a starting value the mode can never hold, which
// would leave the generated Lua comparing against something that never matches.
func checkInitialValue(name string, kind store.ModeKind, values []string, initial string) error {
	if kind == store.ModeKindBoolean {
		if initial != "true" && initial != "false" {
			return fmt.Errorf("%w: the boolean mode %s starts at true or false, not %q",
				ErrInvalidMode, name, initial)
		}
		return nil
	}

	if !contains(values, initial) {
		return fmt.Errorf("%w: %s cannot start at %q, which is not one of its values",
			ErrInvalidMode, name, initial)
	}
	return nil
}

func normalizeModeValues(name string, raw []string) ([]string, error) {
	if len(raw) == 0 || len(raw) > MaxModeValues {
		return nil, fmt.Errorf("%w: %s needs 1 to %d values", ErrInvalidMode, name, MaxModeValues)
	}

	values := make([]string, 0, len(raw))
	for _, value := range raw {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" || len(trimmed) > MaxModeValueLength {
			return nil, fmt.Errorf("%w: a value of %s is 1 to %d characters",
				ErrInvalidMode, name, MaxModeValueLength)
		}
		if contains(values, trimmed) {
			return nil, fmt.Errorf("%w: %s lists %q twice", ErrInvalidMode, name, trimmed)
		}
		values = append(values, trimmed)
	}
	return values, nil
}

// contains compares folded: two values that differ only in case would be one
// value to anyone reading the generated Lua.
func contains(values []string, want string) bool {
	for _, value := range values {
		if strings.EqualFold(value, want) {
			return true
		}
	}
	return false
}

func trimOptional(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
