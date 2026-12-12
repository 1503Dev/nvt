package nvt

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Config is stored as JSON in <data dir>/config.json. Both nvti and nvtm read
// it; only nvtm writes it.
type Config struct {
	// Default is the version used when --nvt-use is not given.
	Default string `json:"default,omitempty"`
	// Installed lists installed versions such as "v22.1.0".
	Installed []string `json:"installed"`
	// LTS lists installed versions that are Node.js LTS releases.
	LTS []string `json:"lts,omitempty"`
}

// LoadConfig reads the configuration file. A missing file is not an error; it
// returns an empty configuration instead.
func LoadConfig() (*Config, error) {
	path, err := ConfigPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Config{}, nil
		}
		return nil, fmt.Errorf("%s: %w", T("config.failed.to.read.config", path), err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("%s: %w", T("config.failed.to.parse.config", path), err)
	}
	cfg.normalize()
	return &cfg, nil
}

func (c *Config) normalize() {
	seen := make(map[string]bool, len(c.Installed))
	out := c.Installed[:0]
	for _, v := range c.Installed {
		v = NormalizeVersion(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	c.Installed = out
	SortVersions(c.Installed)
	if c.Default != "" {
		c.Default = NormalizeVersion(c.Default)
	}

	ltsSeen := make(map[string]bool, len(c.LTS))
	lts := c.LTS[:0]
	for _, v := range c.LTS {
		v = NormalizeVersion(v)
		if v == "" || ltsSeen[v] || !seen[v] {
			continue
		}
		ltsSeen[v] = true
		lts = append(lts, v)
	}
	c.LTS = lts
	SortVersions(c.LTS)
}

// Save writes the configuration file atomically.
func (c *Config) Save() error {
	c.normalize()

	path, err := ConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("%s: %w", T("config.failed.to.create.config.directory"), err)
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.json")
	if err != nil {
		return fmt.Errorf("%s: %w", T("config.failed.to.write.config"), err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("%s: %w", T("config.failed.to.write.config"), err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("%s: %w", T("config.failed.to.write.config"), err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("%s: %w", T("config.failed.to.save.config", path), err)
	}
	return nil
}

// Has reports whether version is in the installed list.
func (c *Config) Has(version string) bool {
	version = NormalizeVersion(version)
	for _, v := range c.Installed {
		if v == version {
			return true
		}
	}
	return false
}

// Add inserts version into the installed list if absent.
func (c *Config) Add(version string) {
	version = NormalizeVersion(version)
	if version == "" || c.Has(version) {
		return
	}
	c.Installed = append(c.Installed, version)
	SortVersions(c.Installed)
}

// IsLTS reports whether version was installed from an LTS release.
func (c *Config) IsLTS(version string) bool {
	version = NormalizeVersion(version)
	for _, v := range c.LTS {
		if v == version {
			return true
		}
	}
	return false
}

// SetLTS marks or unmarks an installed version as LTS.
func (c *Config) SetLTS(version string, lts bool) {
	version = NormalizeVersion(version)
	if version == "" {
		return
	}
	if !lts {
		out := c.LTS[:0]
		for _, v := range c.LTS {
			if v != version {
				out = append(out, v)
			}
		}
		c.LTS = out
		return
	}
	if c.IsLTS(version) {
		return
	}
	c.LTS = append(c.LTS, version)
	SortVersions(c.LTS)
}

// Remove deletes version from the installed list and clears Default if needed.
func (c *Config) Remove(version string) {
	version = NormalizeVersion(version)
	out := c.Installed[:0]
	for _, v := range c.Installed {
		if v != version {
			out = append(out, v)
		}
	}
	c.Installed = out
	if c.Default == version {
		c.Default = ""
	}
	lts := c.LTS[:0]
	for _, v := range c.LTS {
		if v != version {
			lts = append(lts, v)
		}
	}
	c.LTS = lts
}
