// Package config loads the service's YAML configuration and merges it over
// built-in defaults, so the service runs with sane behavior even with no
// config files at all. Default() populates every field, Load() applies
// yaml.Unmarshal on top of it once per file for a cheap partial merge,
// validate() rejects values that Default() would never produce but a
// hand-edited file could.
//
// config/config.yaml.dist is the single source of truth for every available
// field, checked into git with a comment on each one. Everything else under
// config/*.yaml is a real, gitignored override file the service actually
// loads — there can be any number of them (e.g. config.yaml for the bulk of
// it, plus a separate secrets-adjacent-but-not-secret file), each applied in
// the order cmd/<service>/main.go's configFilePaths discovers them
// (alphabetical, via os.ReadDir), later files overriding earlier ones
// field-by-field. This mirrors miranda's internal/config exactly — see that
// package's doc comment for the same pattern applied to a much larger
// config tree.
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Config is the root of the service's configuration tree.
//
// Add fields here as the service grows (a database path, a third-party API
// key env var name, tool-specific limits, ...) — follow the same pattern:
// give every new field a value in Default() and a check in validate() if an
// empty/zero value would be unsafe to run with.
type Config struct {
	HTTPAddr     string        `yaml:"http_addr"`
	AuthTokenEnv string        `yaml:"auth_token_env"`
	Logging      LoggingConfig `yaml:"logging"`
}

// LoggingConfig controls slog output level and verbosity.
type LoggingConfig struct {
	// Level is one of "debug", "info", "warn", "error". At "debug", verbose
	// per-request logs are routed to logs/debug.log instead of stdout to
	// avoid flooding the systemd journal — see cmd/miranda-service/main.go.
	Level string `yaml:"level"`
}

// Default returns the built-in configuration. Every field has a safe,
// runnable value so a missing or empty config.yaml still produces a working
// service.
func Default() Config {
	return Config{
		// TODO: pick a port that doesn't collide with sibling Miranda services.
		HTTPAddr: ":8790",
		// TODO: rename to a name specific to this service, e.g. TASKS_MCP_TOKEN.
		AuthTokenEnv: "SERVICE_MCP_TOKEN",
		Logging: LoggingConfig{
			Level: "info",
		},
	}
}

// Load reads each YAML file in paths, in order, and merges it over
// Default(). A missing file is not an error — it's simply skipped, so the
// caller can glob a config directory without checking which of the expected
// files actually exist.
//
// yaml.Unmarshal only overwrites fields present in a given document, so
// starting from a fully-populated default struct and unmarshaling each file
// on top gives a cheap partial merge without a separate deep-merge step.
// Later paths win over earlier ones field-by-field; a slice-typed field
// (there are none yet, but see miranda's mcp.servers/users for the shape) is
// replaced wholesale by whichever file last sets it, so such a field should
// live in exactly one file.
func Load(paths ...string) (Config, error) {
	cfg := Default()

	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return cfg, fmt.Errorf("config: read %s: %w", path, err)
		}

		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return cfg, fmt.Errorf("config: parse %s: %w", path, err)
		}
	}

	if err := cfg.validate(); err != nil {
		return cfg, err
	}

	return cfg, nil
}

func (c Config) validate() error {
	if c.HTTPAddr == "" {
		return fmt.Errorf("config: http_addr must not be empty")
	}
	if c.AuthTokenEnv == "" {
		return fmt.Errorf("config: auth_token_env must not be empty")
	}
	switch c.Logging.Level {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("config: logging.level must be one of debug|info|warn|error, got %q", c.Logging.Level)
	}
	return nil
}
