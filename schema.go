package configver

import (
	"fmt"

	"github.com/mieubrisse/stacktrace"
	"gopkg.in/yaml.v3"
)

// Schema holds an immutable, validated set of version definitions that can migrate
// YAML config from any registered version to the latest version.
// The Latest type parameter is the Go struct type for the latest config version.
type Schema[Latest any] struct {
	versionKey     string
	defaultVersion Version
	latestVersion  Version
	deserializers  map[Version]Deserializer
	migrators      map[Version]Migrator
}

// MigrateToLatest deserializes the given YAML bytes and migrates the resulting config
// through all intermediate versions until it reaches the latest version.
func (s *Schema[Latest]) MigrateToLatest(yamlBytes []byte) (*Latest, error) {
	// Step 1: Unmarshal into a generic map to read the version key
	var rawMap map[string]any
	if err := yaml.Unmarshal(yamlBytes, &rawMap); err != nil {
		return nil, stacktrace.Propagate(err, "failed to unmarshal YAML for version detection")
	}

	// Step 2: Determine the version
	detectedVersion := s.defaultVersion
	if rawVal, exists := rawMap[s.versionKey]; exists {
		parsed, err := parseVersionValue(rawVal)
		if err != nil {
			return nil, stacktrace.Propagate(err, "failed to parse version key '%s'", s.versionKey)
		}
		detectedVersion = parsed
	}

	// Step 3: Reject versions newer than latest
	if detectedVersion > s.latestVersion {
		return nil, stacktrace.NewError(
			"config version %d is newer than the latest supported version %d; please upgrade this tool",
			detectedVersion,
			s.latestVersion,
		)
	}

	// Step 4: Deserialize using the detected version's deserializer
	deserializer, exists := s.deserializers[detectedVersion]
	if !exists {
		return nil, stacktrace.NewError("no deserializer registered for version %d", detectedVersion)
	}
	current, err := deserializer(yamlBytes)
	if err != nil {
		return nil, stacktrace.Propagate(err, "failed to deserialize config at version %d", detectedVersion)
	}

	// Step 5: Migrate through each version up to latest
	for v := detectedVersion; v < s.latestVersion; v++ {
		migrator, exists := s.migrators[v]
		if !exists {
			return nil, stacktrace.NewError("no migrator registered for version %d", v)
		}
		current, err = migrator(current)
		if err != nil {
			return nil, stacktrace.Propagate(err, "failed to migrate config from version %d to %d", v, v+1)
		}
	}

	// Step 6: Assert the final result to *Latest
	result, ok := current.(*Latest)
	if !ok {
		return nil, stacktrace.NewError(
			"migration produced type %T, but expected *%T",
			current,
			*new(Latest),
		)
	}
	return result, nil
}

// parseVersionValue extracts a Version from the various numeric types that a YAML
// parser may produce.
func parseVersionValue(raw any) (Version, error) {
	switch v := raw.(type) {
	case int:
		if v < 0 {
			return 0, fmt.Errorf("version cannot be negative: %d", v)
		}
		return Version(v), nil
	case float64:
		if v < 0 {
			return 0, fmt.Errorf("version cannot be negative: %f", v)
		}
		return Version(uint(v)), nil
	case uint:
		return Version(v), nil
	case uint64:
		return Version(v), nil
	case int64:
		if v < 0 {
			return 0, fmt.Errorf("version cannot be negative: %d", v)
		}
		return Version(v), nil
	default:
		return 0, fmt.Errorf("unsupported version value type %T: %v", raw, raw)
	}
}
