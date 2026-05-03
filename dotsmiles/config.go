package dotsmiles

import (
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type configFile struct {
	Data map[string]any `yaml:"data"`
}

func (a *App) configPath() string {
	return filepath.Join(a.HomeDir, ".local", "dotsmiles", "config.yaml")
}

func (a *App) LoadConfig() (map[string]any, error) {
	data, err := os.ReadFile(a.configPath())
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]any{}, nil
		}
		return nil, err
	}
	var cfg configFile
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	if cfg.Data == nil {
		return map[string]any{}, nil
	}
	return cfg.Data, nil
}
