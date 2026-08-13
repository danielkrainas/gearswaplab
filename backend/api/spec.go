// Package apispec embeds the OpenAPI document so the running service can
// serve the exact contract it was built against. Client generation (including
// the Nuxt app's) should pull from the served document rather than a copy.
package apispec

import _ "embed"

// YAML is the raw contents of openapi.yaml.
//
//go:embed openapi.yaml
var YAML []byte
