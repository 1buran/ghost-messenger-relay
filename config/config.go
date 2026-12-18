// Package config provides typed access to the relay INI configuration.
package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/ini.v1"
)

// Config wraps a loaded INI file and provides typed accessors with defaults.
type Config struct {
	file *ini.File
	dir  string
}

// Load reads the INI configuration at path. Relative paths returned by Path are
// resolved against the directory of the config file.
func Load(path string) (Config, error) {
	if strings.TrimSpace(path) == "" {
		return Config{}, errors.New("config path is empty")
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return Config{}, fmt.Errorf("failed to resolve config path %q: %w", path, err)
	}
	file, err := ini.LoadSources(ini.LoadOptions{Insensitive: true}, absPath)
	if err != nil {
		return Config{}, fmt.Errorf("failed to load config %q: %w", path, err)
	}
	return Config{file: file, dir: filepath.Dir(absPath)}, nil
}

// String reads a string value and returns the first default value when the key
// is missing.
func (c Config) String(section, key string, defaultVal ...string) string {
	if k, ok := c.key(section, key); ok {
		if value := strings.TrimSpace(k.String()); value != "" {
			return value
		}
	}
	if len(defaultVal) > 0 {
		return defaultVal[0]
	}
	return ""
}

// Path reads a path value, resolves relative paths against the config file
// directory and returns def when the key is missing.
func (c Config) Path(section, key, def string) string {
	path := strings.TrimSpace(c.String(section, key, def))
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Clean(filepath.Join(c.dir, path))
}

// Strings reads a comma-separated list and returns defaults when the key is
// missing or the resulting list is empty.
func (c Config) Strings(section, key string, defaults []string) []string {
	if k, ok := c.key(section, key); ok {
		if values := k.Strings(","); len(values) > 0 {
			return values
		}
	}
	return defaults
}

// Int reads an integer value and returns the first default value when the key
// is missing or invalid.
func (c Config) Int(section, key string, defaultVal ...int) int {
	var value int
	if len(defaultVal) > 0 {
		value = defaultVal[0]
	}
	k, ok := c.key(section, key)
	if !ok {
		return value
	}
	parsed, err := k.Int()
	if err != nil {
		return value
	}
	return parsed
}

// Int64 reads an int64 value and returns the first default value when the key
// is missing or invalid.
func (c Config) Int64(section, key string, defaultVal ...int64) int64 {
	var value int64
	if len(defaultVal) > 0 {
		value = defaultVal[0]
	}
	k, ok := c.key(section, key)
	if !ok {
		return value
	}
	parsed, err := k.Int64()
	if err != nil {
		return value
	}
	return parsed
}

// Duration reads a duration value and returns the first default value when the
// key is missing or invalid.
func (c Config) Duration(section, key string, defaultVal ...time.Duration) time.Duration {
	var value time.Duration
	if len(defaultVal) > 0 {
		value = defaultVal[0]
	}
	k, ok := c.key(section, key)
	if !ok {
		return value
	}
	parsed, err := k.Duration()
	if err != nil {
		return value
	}
	return parsed
}

func (c Config) key(section, name string) (*ini.Key, bool) {
	sec, err := c.file.GetSection(section)
	if err != nil {
		return nil, false
	}
	key, err := sec.GetKey(name)
	if err != nil {
		return nil, false
	}
	return key, true
}
