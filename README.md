configver
=========

A Go library for versioned YAML config files with type-safe migrations. Define config structs for each version, register deserializers and migration functions, and get back a strongly-typed pointer to the latest version — no manual type assertions needed.

Usage
-----

Define a struct per config version:

```go
type AppConfigV0 struct {
    Name string `yaml:"name"`
}

type AppConfigV1 struct {
    ConfigVersion uint   `yaml:"config-version"`
    Name          string `yaml:"name"`
    Email         string `yaml:"email"`
}

type AppConfigV2 struct {
    ConfigVersion uint   `yaml:"config-version"`
    FullName      string `yaml:"full-name"`
    Email         string `yaml:"email"`
    Age           int    `yaml:"age"`
}
```

Build a schema with typed deserializers and migrators:

```go
schema, err := configver.NewSchemaBuilder[AppConfigV2]().
    WithVersionKey("config-version").
    RegisterVersion(0,
        configver.TypedDeserializer[AppConfigV0](),
        configver.TypedMigrator(func(old *AppConfigV0) (*AppConfigV1, error) {
            return &AppConfigV1{Name: old.Name, Email: ""}, nil
        }),
    ).
    RegisterVersion(1,
        configver.TypedDeserializer[AppConfigV1](),
        configver.TypedMigrator(func(old *AppConfigV1) (*AppConfigV2, error) {
            return &AppConfigV2{FullName: old.Name, Email: old.Email}, nil
        }),
    ).
    RegisterLatestVersion(2,
        configver.TypedDeserializer[AppConfigV2](),
    ).
    Build()
```

Migrate any version of YAML to the latest struct:

```go
// Returns *AppConfigV2 directly
result, err := schema.MigrateToLatest(yamlBytes)
```

How it works
------------

1. The YAML is partially unmarshaled to read the version key (default: `config-version`). If the key is absent, a configurable default version is used.
2. The appropriate deserializer turns the raw YAML into the correct version's struct.
3. Migrators run in sequence from the detected version up to the latest.
4. The final result is returned as a typed pointer to the latest config struct.

The `Build()` method validates that versions are contiguous (0 through N), every non-latest version has a migrator, and the latest version is the highest registered.

Install
-------

```
go get github.com/mieubrisse/configver
```

Requires Go 1.22+ (generics with type inference).
