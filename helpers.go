package configver

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// TypedDeserializer creates a Deserializer that unmarshals YAML into a new instance of T
// and returns a pointer to it.
func TypedDeserializer[T any]() Deserializer {
	return func(yamlBytes []byte) (any, error) {
		result := new(T)
		if err := yaml.Unmarshal(yamlBytes, result); err != nil {
			return nil, fmt.Errorf("failed to deserialize into %T: %w", result, err)
		}
		return result, nil
	}
}

// TypedMigrator creates a Migrator that asserts the input to *From, calls the provided
// migration function, and returns the result. This allows users to write fully type-safe
// migration functions without manual type assertions.
func TypedMigrator[From, To any](fn func(from *From) (*To, error)) Migrator {
	return func(oldConfig any) (any, error) {
		typed, ok := oldConfig.(*From)
		if !ok {
			return nil, fmt.Errorf("expected *%T but got %T", *new(From), oldConfig)
		}
		result, err := fn(typed)
		if err != nil {
			return nil, err
		}
		return result, nil
	}
}
