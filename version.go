package configver

// Version represents a config schema version number.
type Version uint

// Deserializer takes raw YAML bytes and returns a deserialized config object.
type Deserializer func(yamlBytes []byte) (any, error)

// Migrator takes a config object of one version and returns the next version's config object.
type Migrator func(oldConfig any) (any, error)
