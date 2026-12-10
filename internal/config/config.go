package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

var Version = "dev_x.x.x"

type Config struct {
	App            string   `json:"app"`
	Version        string   `json:"version"`
	BinaryPath     string   `json:"binary_path"`
	Operation      string   `json:"operation"`
	PackageManager string   `json:"package_manager"`
	BuildFiles     []string `json:"build_files"`
	GitName        string   `json:"git_name"`
	GitEmail       string   `json:"git_email"`
	GitBranch      string   `json:"git_branch"`
	GHPath         string   `json:"-"`
	SelectedPkgs   []string `json:"selected_pkgs"`
	Presets        []string `json:"presets"`
	SkipConfigure  bool     `json:"skip_configure"`
	Confirm        bool     `json:"-"`
	StartOver      bool     `json:"-"`
}

type DynamicPackage struct {
	Label           string
	CandidateGroups [][]string
	GetPrefix       func(goos, pm string, hasResolved bool) []string
}

type MacPortRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

type DeleteResult struct {
	Deleted []string
	Failed  []string
}

func Load() (*Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("getting home directory: %w", err)
	}

	path := filepath.Join(home, ".config", "stash", "config.json")

	conf := Config{
		SelectedPkgs: []string{},
		BuildFiles:   []string{},
		BinaryPath:   filepath.Join(home, ".local", "bin", "stash"),
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &conf, nil
		}
		return nil, err
	}

	if err := json.Unmarshal(data, &conf); err != nil {
		return nil, err
	}

	if conf.BinaryPath == "" {
		conf.BinaryPath = filepath.Join(home, ".local", "bin", "stash")
	}

	return &conf, nil
}

func (c *Config) Save() error {
	c.App = "stash"

	if c.Version == "" {
		c.Version = Version
	}

	home, _ := os.UserHomeDir()
	configDir := filepath.Join(home, ".config", "stash")
	path := filepath.Join(configDir, "config.json")

	if _, err := os.Stat(configDir); os.IsNotExist(err) {
		if err := os.MkdirAll(configDir, 0755); err != nil {
			return err
		}
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}
