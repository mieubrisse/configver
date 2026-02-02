package configver

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/mieubrisse/stacktrace"
)

const (
	defaultVersionKey     = "config-version"
	defaultDefaultVersion = Version(0)
)

// SchemaBuilder provides a fluent API for constructing a validated Schema.
// Overrides is the latest versioned config struct (typically with pointer fields).
// Resolved is the struct returned by MigrateToLatest (with defaults applied).
// When Overrides and Resolved are the same type, no defaults applier is needed.
type SchemaBuilder[Overrides, Resolved any] struct {
	versionKey     string
	defaultVersion Version

	deserializers map[Version]Deserializer
	migrators     map[Version]Migrator

	latestVersion    *Version
	defaultsApplier  DefaultsApplier[Overrides, Resolved]
	registeredErrors []string
}

// NewSchemaBuilder creates a new SchemaBuilder with sensible defaults.
func NewSchemaBuilder[Overrides, Resolved any]() *SchemaBuilder[Overrides, Resolved] {
	return &SchemaBuilder[Overrides, Resolved]{
		versionKey:     defaultVersionKey,
		defaultVersion: defaultDefaultVersion,
		deserializers:  make(map[Version]Deserializer),
		migrators:      make(map[Version]Migrator),
	}
}

// WithVersionKey sets the YAML key used to detect the config version.
// Defaults to "config-version".
func (b *SchemaBuilder[Overrides, Resolved]) WithVersionKey(key string) *SchemaBuilder[Overrides, Resolved] {
	b.versionKey = key
	return b
}

// WithDefaultVersion sets the version to use when the version key is absent from YAML.
// Defaults to 0.
func (b *SchemaBuilder[Overrides, Resolved]) WithDefaultVersion(v Version) *SchemaBuilder[Overrides, Resolved] {
	b.defaultVersion = v
	return b
}

// RegisterVersion registers a non-latest version with its deserializer and migrator.
func (b *SchemaBuilder[Overrides, Resolved]) RegisterVersion(v Version, d Deserializer, m Migrator) *SchemaBuilder[Overrides, Resolved] {
	if _, exists := b.deserializers[v]; exists {
		b.registeredErrors = append(b.registeredErrors, fmt.Sprintf("version %d registered more than once", v))
		return b
	}
	b.deserializers[v] = d
	b.migrators[v] = m
	return b
}

// RegisterLatestVersion registers the latest version with its deserializer.
// No migrator is needed for the latest version.
func (b *SchemaBuilder[Overrides, Resolved]) RegisterLatestVersion(v Version, d Deserializer) *SchemaBuilder[Overrides, Resolved] {
	if b.latestVersion != nil {
		b.registeredErrors = append(b.registeredErrors, fmt.Sprintf(
			"RegisterLatestVersion called more than once (first: %d, second: %d)",
			*b.latestVersion, v,
		))
		return b
	}
	if _, exists := b.deserializers[v]; exists {
		b.registeredErrors = append(b.registeredErrors, fmt.Sprintf("version %d registered more than once", v))
		return b
	}
	latestV := v
	b.latestVersion = &latestV
	b.deserializers[v] = d
	return b
}

// WithDefaultsApplier sets the function that converts an Overrides struct into a Resolved
// struct by filling in default values for any unset fields.
// This is required when Overrides and Resolved are different types.
func (b *SchemaBuilder[Overrides, Resolved]) WithDefaultsApplier(fn DefaultsApplier[Overrides, Resolved]) *SchemaBuilder[Overrides, Resolved] {
	b.defaultsApplier = fn
	return b
}

// Build validates the builder state and returns an immutable Schema.
func (b *SchemaBuilder[Overrides, Resolved]) Build() (*Schema[Overrides, Resolved], error) {
	var errors []string
	errors = append(errors, b.registeredErrors...)

	if len(b.deserializers) == 0 {
		errors = append(errors, "no versions registered")
		return nil, stacktrace.NewError("schema validation failed:\n  - %s", strings.Join(errors, "\n  - "))
	}

	if b.latestVersion == nil {
		errors = append(errors, "RegisterLatestVersion was never called")
		return nil, stacktrace.NewError("schema validation failed:\n  - %s", strings.Join(errors, "\n  - "))
	}

	latestVersion := *b.latestVersion

	// Verify latest is the highest version
	for v := range b.deserializers {
		if v > latestVersion {
			errors = append(errors, fmt.Sprintf(
				"version %d is higher than the registered latest version %d",
				v, latestVersion,
			))
		}
	}

	// Verify contiguous versions from 0 to latestVersion
	for v := Version(0); v <= latestVersion; v++ {
		if _, exists := b.deserializers[v]; !exists {
			errors = append(errors, fmt.Sprintf("version %d is missing (versions must be contiguous from 0 to %d)", v, latestVersion))
		}
	}

	// Verify every non-latest version has a migrator
	for v := Version(0); v < latestVersion; v++ {
		if _, exists := b.migrators[v]; !exists {
			// Only report if the version was registered (missing version already reported above)
			if _, desExists := b.deserializers[v]; desExists {
				errors = append(errors, fmt.Sprintf("version %d is missing a migrator", v))
			}
		}
	}

	// Resolve the defaults applier
	defaultsApplier := b.defaultsApplier
	if defaultsApplier == nil {
		overridesType := reflect.TypeFor[Overrides]()
		resolvedType := reflect.TypeFor[Resolved]()
		if overridesType != resolvedType {
			errors = append(errors, fmt.Sprintf(
				"Overrides type %s differs from Resolved type %s, but no defaults applier was provided; call WithDefaultsApplier",
				overridesType,
				resolvedType,
			))
		} else {
			// Identity defaults applier: Overrides and Resolved are the same type.
			// We go through 'any' to perform the type assertion, which is safe
			// because we verified the types are identical at build time.
			defaultsApplier = func(overrides *Overrides) (*Resolved, error) {
				return any(overrides).(*Resolved), nil
			}
		}
	}

	if len(errors) > 0 {
		return nil, stacktrace.NewError("schema validation failed:\n  - %s", strings.Join(errors, "\n  - "))
	}

	return &Schema[Overrides, Resolved]{
		versionKey:      b.versionKey,
		defaultVersion:  b.defaultVersion,
		latestVersion:   latestVersion,
		deserializers:   b.deserializers,
		migrators:       b.migrators,
		defaultsApplier: defaultsApplier,
	}, nil
}
