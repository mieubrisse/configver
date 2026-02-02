package configver

import (
	"fmt"
	"strings"

	"github.com/mieubrisse/stacktrace"
)

const (
	defaultVersionKey     = "config-version"
	defaultDefaultVersion = Version(0)
)

// SchemaBuilder provides a fluent API for constructing a validated Schema.
type SchemaBuilder[Latest any] struct {
	versionKey     string
	defaultVersion Version

	deserializers map[Version]Deserializer
	migrators     map[Version]Migrator

	latestVersion    *Version
	registeredErrors []string
}

// NewSchemaBuilder creates a new SchemaBuilder with sensible defaults.
func NewSchemaBuilder[Latest any]() *SchemaBuilder[Latest] {
	return &SchemaBuilder[Latest]{
		versionKey:     defaultVersionKey,
		defaultVersion: defaultDefaultVersion,
		deserializers:  make(map[Version]Deserializer),
		migrators:      make(map[Version]Migrator),
	}
}

// WithVersionKey sets the YAML key used to detect the config version.
// Defaults to "config-version".
func (b *SchemaBuilder[Latest]) WithVersionKey(key string) *SchemaBuilder[Latest] {
	b.versionKey = key
	return b
}

// WithDefaultVersion sets the version to use when the version key is absent from YAML.
// Defaults to 0.
func (b *SchemaBuilder[Latest]) WithDefaultVersion(v Version) *SchemaBuilder[Latest] {
	b.defaultVersion = v
	return b
}

// RegisterVersion registers a non-latest version with its deserializer and migrator.
func (b *SchemaBuilder[Latest]) RegisterVersion(v Version, d Deserializer, m Migrator) *SchemaBuilder[Latest] {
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
func (b *SchemaBuilder[Latest]) RegisterLatestVersion(v Version, d Deserializer) *SchemaBuilder[Latest] {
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

// Build validates the builder state and returns an immutable Schema.
func (b *SchemaBuilder[Latest]) Build() (*Schema[Latest], error) {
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

	if len(errors) > 0 {
		return nil, stacktrace.NewError("schema validation failed:\n  - %s", strings.Join(errors, "\n  - "))
	}

	return &Schema[Latest]{
		versionKey:     b.versionKey,
		defaultVersion: b.defaultVersion,
		latestVersion:  latestVersion,
		deserializers:  b.deserializers,
		migrators:      b.migrators,
	}, nil
}
