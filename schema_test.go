package configver

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Test fixture structs
// ---------------------------------------------------------------------------

type ConfigV0 struct {
	Name string `yaml:"name"`
}

type ConfigV1 struct {
	ConfigVersion uint   `yaml:"config-version"`
	Name          string `yaml:"name"`
	Email         string `yaml:"email"`
}

type ConfigV2 struct {
	ConfigVersion uint   `yaml:"config-version"`
	FullName      string `yaml:"full-name"`
	Email         string `yaml:"email"`
	Age           int    `yaml:"age"`
}

// ---------------------------------------------------------------------------
// Helpers to build common schemas
// ---------------------------------------------------------------------------

func buildThreeVersionSchema() (*Schema[ConfigV2], error) {
	return NewSchemaBuilder[ConfigV2]().
		WithVersionKey("config-version").
		WithDefaultVersion(0).
		RegisterVersion(0,
			TypedDeserializer[ConfigV0](),
			TypedMigrator(func(old *ConfigV0) (*ConfigV1, error) {
				return &ConfigV1{
					ConfigVersion: 1,
					Name:          old.Name,
					Email:         "",
				}, nil
			}),
		).
		RegisterVersion(1,
			TypedDeserializer[ConfigV1](),
			TypedMigrator(func(old *ConfigV1) (*ConfigV2, error) {
				return &ConfigV2{
					ConfigVersion: 2,
					FullName:      old.Name,
					Email:         old.Email,
					Age:           0,
				}, nil
			}),
		).
		RegisterLatestVersion(2,
			TypedDeserializer[ConfigV2](),
		).
		Build()
}

// ===========================================================================
// Build validation tests
// ===========================================================================

func TestBuild_NoVersionsRegistered(t *testing.T) {
	_, err := NewSchemaBuilder[ConfigV0]().Build()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no versions registered")
}

func TestBuild_NoLatestVersion(t *testing.T) {
	_, err := NewSchemaBuilder[ConfigV0]().
		RegisterVersion(0, TypedDeserializer[ConfigV0](), func(old any) (any, error) { return old, nil }).
		Build()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "RegisterLatestVersion was never called")
}

func TestBuild_SingleVersionAsLatest(t *testing.T) {
	schema, err := NewSchemaBuilder[ConfigV0]().
		RegisterLatestVersion(0, TypedDeserializer[ConfigV0]()).
		Build()
	require.NoError(t, err)
	assert.NotNil(t, schema)
}

func TestBuild_NonContiguousVersions(t *testing.T) {
	_, err := NewSchemaBuilder[ConfigV2]().
		RegisterVersion(0,
			TypedDeserializer[ConfigV0](),
			TypedMigrator(func(old *ConfigV0) (*ConfigV2, error) {
				return &ConfigV2{FullName: old.Name}, nil
			}),
		).
		RegisterLatestVersion(2, TypedDeserializer[ConfigV2]()).
		Build()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "version 1 is missing")
}

func TestBuild_DuplicateVersion(t *testing.T) {
	_, err := NewSchemaBuilder[ConfigV1]().
		RegisterVersion(0, TypedDeserializer[ConfigV0](), func(old any) (any, error) { return old, nil }).
		RegisterVersion(0, TypedDeserializer[ConfigV0](), func(old any) (any, error) { return old, nil }).
		RegisterLatestVersion(1, TypedDeserializer[ConfigV1]()).
		Build()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "registered more than once")
}

func TestBuild_LatestNotHighest(t *testing.T) {
	_, err := NewSchemaBuilder[ConfigV0]().
		RegisterLatestVersion(0, TypedDeserializer[ConfigV0]()).
		RegisterVersion(1, TypedDeserializer[ConfigV1](), func(old any) (any, error) { return old, nil }).
		Build()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "higher than the registered latest version")
}

func TestBuild_DuplicateLatestVersion(t *testing.T) {
	_, err := NewSchemaBuilder[ConfigV1]().
		RegisterVersion(0, TypedDeserializer[ConfigV0](), func(old any) (any, error) { return old, nil }).
		RegisterLatestVersion(1, TypedDeserializer[ConfigV1]()).
		RegisterLatestVersion(1, TypedDeserializer[ConfigV1]()).
		Build()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "RegisterLatestVersion called more than once")
}

// ===========================================================================
// Migration tests (end-to-end)
// ===========================================================================

func TestMigrate_SingleVersionNoVersionKey(t *testing.T) {
	schema, err := NewSchemaBuilder[ConfigV0]().
		RegisterLatestVersion(0, TypedDeserializer[ConfigV0]()).
		Build()
	require.NoError(t, err)

	yamlBytes := []byte("name: Alice")
	result, err := schema.MigrateToLatest(yamlBytes)
	require.NoError(t, err)
	assert.Equal(t, "Alice", result.Name)
}

func TestMigrate_AlreadyAtLatest(t *testing.T) {
	schema, err := buildThreeVersionSchema()
	require.NoError(t, err)

	yamlBytes := []byte(`
config-version: 2
full-name: Alice Smith
email: alice@example.com
age: 30
`)
	result, err := schema.MigrateToLatest(yamlBytes)
	require.NoError(t, err)
	assert.Equal(t, "Alice Smith", result.FullName)
	assert.Equal(t, "alice@example.com", result.Email)
	assert.Equal(t, 30, result.Age)
}

func TestMigrate_SequentialV0ToV2(t *testing.T) {
	schema, err := buildThreeVersionSchema()
	require.NoError(t, err)

	yamlBytes := []byte("name: Bob")
	result, err := schema.MigrateToLatest(yamlBytes)
	require.NoError(t, err)
	assert.Equal(t, "Bob", result.FullName)
	assert.Equal(t, "", result.Email)
	assert.Equal(t, 0, result.Age)
}

func TestMigrate_V1ToV2(t *testing.T) {
	schema, err := buildThreeVersionSchema()
	require.NoError(t, err)

	yamlBytes := []byte(`
config-version: 1
name: Carol
email: carol@example.com
`)
	result, err := schema.MigrateToLatest(yamlBytes)
	require.NoError(t, err)
	assert.Equal(t, "Carol", result.FullName)
	assert.Equal(t, "carol@example.com", result.Email)
	assert.Equal(t, 0, result.Age)
}

func TestMigrate_MissingVersionKeyUsesDefault(t *testing.T) {
	schema, err := buildThreeVersionSchema()
	require.NoError(t, err)

	// No config-version key => default version 0
	yamlBytes := []byte("name: DefaultUser")
	result, err := schema.MigrateToLatest(yamlBytes)
	require.NoError(t, err)
	assert.Equal(t, "DefaultUser", result.FullName)
}

func TestMigrate_CustomVersionKey(t *testing.T) {
	schema, err := NewSchemaBuilder[ConfigV0]().
		WithVersionKey("schema-ver").
		RegisterLatestVersion(0, TypedDeserializer[ConfigV0]()).
		Build()
	require.NoError(t, err)

	yamlBytes := []byte("name: CustomKey")
	result, err := schema.MigrateToLatest(yamlBytes)
	require.NoError(t, err)
	assert.Equal(t, "CustomKey", result.Name)
}

func TestMigrate_VersionTooNew(t *testing.T) {
	schema, err := buildThreeVersionSchema()
	require.NoError(t, err)

	yamlBytes := []byte(`
config-version: 99
full-name: Future
`)
	_, err = schema.MigrateToLatest(yamlBytes)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "newer than the latest supported version")
	assert.Contains(t, err.Error(), "please upgrade")
}

func TestMigrate_InvalidYAML(t *testing.T) {
	schema, err := buildThreeVersionSchema()
	require.NoError(t, err)

	yamlBytes := []byte("{{invalid yaml::")
	_, err = schema.MigrateToLatest(yamlBytes)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unmarshal")
}

func TestMigrate_MigratorError(t *testing.T) {
	schema, err := NewSchemaBuilder[ConfigV1]().
		RegisterVersion(0,
			TypedDeserializer[ConfigV0](),
			func(old any) (any, error) {
				return nil, fmt.Errorf("intentional migration error")
			},
		).
		RegisterLatestVersion(1, TypedDeserializer[ConfigV1]()).
		Build()
	require.NoError(t, err)

	yamlBytes := []byte("name: FailMigrate")
	_, err = schema.MigrateToLatest(yamlBytes)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "intentional migration error")
}

func TestMigrate_WrongTypeFromMigrator(t *testing.T) {
	schema, err := NewSchemaBuilder[ConfigV1]().
		RegisterVersion(0,
			TypedDeserializer[ConfigV0](),
			func(old any) (any, error) {
				// Return a string instead of *ConfigV1
				return "wrong type", nil
			},
		).
		RegisterLatestVersion(1, TypedDeserializer[ConfigV1]()).
		Build()
	require.NoError(t, err)

	yamlBytes := []byte("name: WrongType")
	_, err = schema.MigrateToLatest(yamlBytes)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "expected")
}

// ===========================================================================
// Helper tests
// ===========================================================================

func TestTypedDeserializer_ValidYAML(t *testing.T) {
	d := TypedDeserializer[ConfigV0]()
	result, err := d([]byte("name: TestName"))
	require.NoError(t, err)
	typed, ok := result.(*ConfigV0)
	require.True(t, ok)
	assert.Equal(t, "TestName", typed.Name)
}

func TestTypedDeserializer_InvalidYAML(t *testing.T) {
	d := TypedDeserializer[ConfigV0]()
	_, err := d([]byte("{{not valid"))
	require.Error(t, err)
}

func TestTypedMigrator_CorrectType(t *testing.T) {
	m := TypedMigrator(func(old *ConfigV0) (*ConfigV1, error) {
		return &ConfigV1{Name: old.Name, Email: "test@test.com"}, nil
	})
	result, err := m(&ConfigV0{Name: "MigrateMe"})
	require.NoError(t, err)
	typed, ok := result.(*ConfigV1)
	require.True(t, ok)
	assert.Equal(t, "MigrateMe", typed.Name)
	assert.Equal(t, "test@test.com", typed.Email)
}

func TestTypedMigrator_WrongInputType(t *testing.T) {
	m := TypedMigrator(func(old *ConfigV0) (*ConfigV1, error) {
		return &ConfigV1{Name: old.Name}, nil
	})
	_, err := m("not a *ConfigV0")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "expected")
}
