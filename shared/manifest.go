package shared

import (
	"errors"
	"fmt"

	"gopkg.in/yaml.v3"
)

// PostgresConfig specifies how sessiond locates the Postgres database to track.
type PostgresConfig struct {
	URLEnv string `json:"url_env" yaml:"url_env"`
}

// DatabaseConfig holds database tracking settings declared in eden.yaml.
type DatabaseConfig struct {
	Postgres *PostgresConfig `json:"postgres,omitempty" yaml:"postgres,omitempty"`
}

// Manifest represents the eden.yaml file declared in each tracked machine.
type Manifest struct {
	Files    []string       `json:"files" yaml:"files"`
	Database DatabaseConfig `json:"database,omitempty" yaml:"database,omitempty"`
	Services []ServiceSpec  `json:"services,omitempty" yaml:"services,omitempty"`
	Test     string         `json:"test,omitempty" yaml:"test,omitempty"`
}

// ParseManifest decodes YAML bytes into a Manifest and validates it.
func ParseManifest(data []byte) (Manifest, error) {
	var m Manifest
	if err := yaml.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("parse eden.yaml: %w", err)
	}
	if err := m.Validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// Validate checks that the manifest declares valid paths, database config, and unique services/ports.
func (m Manifest) Validate() error {
	if len(m.Files) == 0 {
		return errors.New("manifest must declare at least one tracked path in files")
	}
	for i, p := range m.Files {
		if p == "" {
			return fmt.Errorf("manifest files[%d] cannot be empty", i)
		}
	}
	if m.Database.Postgres != nil && m.Database.Postgres.URLEnv == "" {
		return errors.New("manifest database.postgres.url_env cannot be empty")
	}
	seenServices := make(map[string]struct{}, len(m.Services))
	seenPorts := make(map[int]string, len(m.Services))
	for i, svc := range m.Services {
		if svc.Name == "" {
			return fmt.Errorf("manifest services[%d] is missing name", i)
		}
		if svc.Start == "" {
			return fmt.Errorf("manifest service %q is missing start command", svc.Name)
		}
		if _, dup := seenServices[svc.Name]; dup {
			return fmt.Errorf("manifest declares duplicate service %q", svc.Name)
		}
		seenServices[svc.Name] = struct{}{}
		if svc.Port != nil {
			if *svc.Port <= 0 || *svc.Port > 65535 {
				return fmt.Errorf("manifest service %q has invalid port %d", svc.Name, *svc.Port)
			}
			if other, dup := seenPorts[*svc.Port]; dup {
				return fmt.Errorf("manifest port %d claimed by both %q and %q", *svc.Port, other, svc.Name)
			}
			seenPorts[*svc.Port] = svc.Name
		}
	}
	return nil
}
