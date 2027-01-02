// Package config provides the standard layout for standalone servers.
package config

import _ "embed"

//go:embed galaxy.yaml
var GalaxyYAML string

// ExampleYAML supplies defaults and the set of supported configuration keys.
//
//go:embed cyclops.example.yaml
var ExampleYAML string
