package configver

import (
	"fmt"

	"github.com/mieubrisse/stacktrace"
	"gopkg.in/yaml.v3"
)

// Schema holds an immutable, validated set of version definitions that can migrate
// YAML config from any registered version to the latest version.
// The Overrides type parameter is the Go struct type for the latest versioned config
// (typically with pointer fields for optional values).
// The Resolved type parameter is the Go struct returned by MigrateToLatest, with
// defaults applied for any unset fields.
// When Overrides and Resolved are the same type, no defaults applier is needed.
type Schema[Overrides, Resolved any] struct {
	versionKey       string
	defaultVersion   Version
	latestVersion    Version
	deserializers    map[Version]Deserializer
	migrators        map[Version]Migrator
	defaultsApplier  DefaultsApplier[Overrides, Resolved]
}

// MigrateToLatest deserializes the given YAML bytes and migrates the resulting config
// through all intermediate versions until it reaches the latest version, then applies
// defaults to produce the Resolved type.
func (s *Schema[Overrides, Resolved]) MigrateToLatest(yamlBytes []byte) (*Resolved, error) {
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

	// Step 6: Assert the final result to *Overrides
	overrides, ok := current.(*Overrides)
	if !ok {
		return nil, stacktrace.NewError(
			"migration produced type %T, but expected *%T",
			current,
			*new(Overrides),
		)
	}

	// Step 7: Apply defaults to produce *Resolved
	resolved, err := s.defaultsApplier(overrides)
	if err != nil {
		return nil, stacktrace.Propagate(err, "failed to apply defaults")
	}
	return resolved, nil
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
