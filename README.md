configver
=========

A Go library for versioned YAML config files with type-safe migrations. Define config structs for each version, register deserializers and migration functions, and get back a strongly-typed pointer to the latest version — no manual type assertions needed.

Why this repo?
--------------

Most config libraries treat the config file as a contract between the developer and the user: if the developer changes the contract, the user has to update their file. This creates friction — developers avoid renaming or restructuring config because it would break users, and users get frustrated when upgrades require config file surgery.

configver exists to make config **peaceful** — the developer can ship changes quickly and the user doesn't need to do any work unless it's absolutely necessary:

- **Rename properties freely.** A migration function maps the old name to the new one. Users with old config files never notice.
- **Remove properties safely.** As long as the user isn't actively setting a removed property, their config keeps working.
- **Add new fields without breaking old configs.** When the developer adds a field in a new version, the migration function provides a sensible initial value. Users with old configs don't need to manually add the new field.
- **Change types and structure.** A field that was a `string` can become a `[]string`, or flat fields can be nested into a sub-object. Migrations handle arbitrary transformations, not just renames.
- **Omit optional keys.** Users only specify what they care about. A defaults applier fills in sensible values for everything else.
- **Catch typos and stale fields.** The built-in deserializer uses strict YAML parsing — unrecognized fields produce an error instead of being silently dropped.
- **Detect downgraded tools.** If a user has a config from a newer version than the tool supports, they get a clear "please upgrade" error instead of silent misparsing or a cryptic crash.
- **Track the schema.** Each config version is an explicit Go struct. The version history is right there in the code, and the compiler enforces that every migration step is type-safe.

I looked for existing libraries that handle versioned config migration with type safety in Go and didn't find anything, so I wrote this.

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
schema, err := configver.NewSchemaBuilder[AppConfigV2, AppConfigV2]().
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
4. The defaults applier (if registered) converts the latest versioned struct into a resolved struct with defaults filled in. When the two types are the same, this step is an identity operation.
5. The final result is returned as a typed pointer to the resolved config struct.

The `Build()` method validates that versions are contiguous (0 through N), every non-latest version has a migrator, and the latest version is the highest registered.

Install
-------

```
go get github.com/mieubrisse/configver
```

Requires Go 1.22+ (generics with type inference).
