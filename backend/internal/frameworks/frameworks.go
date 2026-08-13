// Package frameworks holds the catalog of code generation targets a project
// can be pinned to.
//
// Projects are not hard-wired to SnugSwap: each entry advertises capability
// flags that the editor uses to enable or disable blocks, and codegen is
// selected per framework id and version.
package frameworks

import "github.com/danielkrainas/gearswaplab/backend/internal/api"

// Capability flag names. Keep these in sync with the editor's block gating.
const (
	CapModes         = "modes"
	CapNamedGearsets = "namedGearsets"
	CapMidcastAll    = "midcastAll"
	CapWeaponSets    = "weaponSets"
	CapUtilSets      = "utilSets"
)

// Catalog is the set of framework targets the service knows about.
type Catalog struct {
	targets []api.FrameworkTarget
}

// Default returns the built-in catalog. It is static for now; a future version
// may load it from the database so targets can be added without a deploy.
func Default() *Catalog {
	return &Catalog{
		targets: []api.FrameworkTarget{
			{
				Id:      "snugswap",
				Name:    "SnugSwap",
				Version: "1.0.0",
				Supports: map[string]bool{
					CapModes:         true,
					CapNamedGearsets: true,
					CapMidcastAll:    true,
					CapWeaponSets:    true,
					CapUtilSets:      true,
				},
			},
		},
	}
}

// All returns every known target.
func (c *Catalog) All() []api.FrameworkTarget {
	out := make([]api.FrameworkTarget, len(c.targets))
	copy(out, c.targets)
	return out
}

// Lookup finds a target by reference.
func (c *Catalog) Lookup(ref api.FrameworkRef) (api.FrameworkTarget, bool) {
	return c.Find(ref.Id, ref.Version)
}

// Find looks a target up by id and version. Callers that only need to know
// whether a target is supported can use it without depending on the API types.
func (c *Catalog) Find(id, version string) (api.FrameworkTarget, bool) {
	for _, t := range c.targets {
		if t.Id == id && t.Version == version {
			return t, true
		}
	}
	return api.FrameworkTarget{}, false
}
