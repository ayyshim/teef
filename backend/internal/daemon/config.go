package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"

	"github.com/ayyshim/teef/backend/internal/domain"
	"gopkg.in/yaml.v3"
)

type Config struct {
	HubURL      string                   `json:"hubUrl"`
	DeviceID    string                   `json:"deviceId"`
	DeviceName  string                   `json:"deviceName"`
	Hostname    string                   `json:"hostname"`
	OS          string                   `json:"os"`
	Location    string                   `json:"location"`
	DeviceToken string                   `json:"deviceToken"`
	SharedDirs  []domain.DeviceDirectory `json:"sharedDirs"`
}

type CustomAdapterSpec struct {
	Name    string   `yaml:"name"`
	Binary  string   `yaml:"binary"`
	Args    []string `yaml:"args"`
	Version []string `yaml:"versionArgs"`
}

type AdaptersFile struct {
	Adapters []CustomAdapterSpec `yaml:"adapters"`
}

func DefaultConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".teef", "device.json")
}

func DefaultAdaptersPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".teef", "adapters.yaml")
}

func DetectOSLabel() string {
	switch runtime.GOOS {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	default:
		return "Linux"
	}
}

func LoadConfig(path string) (*Config, error) {
	if path == "" {
		path = DefaultConfigPath()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			host, _ := os.Hostname()
			return &Config{
				DeviceName: host,
				Hostname:   host,
				OS:         DetectOSLabel(),
				Location:   "Local Machine",
			}, nil
		}
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	if cfg.OS == "" {
		cfg.OS = DetectOSLabel()
	}
	if cfg.Hostname == "" {
		cfg.Hostname, _ = os.Hostname()
	}
	return &cfg, nil
}

func SaveConfig(path string, cfg *Config) error {
	if path == "" {
		path = DefaultConfigPath()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func LoadCustomAdapters(path string) []CustomAdapterSpec {
	if path == "" {
		path = DefaultAdaptersPath()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var f AdaptersFile
	if err := yaml.Unmarshal(raw, &f); err != nil {
		return nil
	}
	return f.Adapters
}
