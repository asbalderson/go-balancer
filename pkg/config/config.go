package config

import (
	"encoding/json"
	"fmt"
	"os"

	"pkg/logging"
)

type ConfigLoader interface {
	LoadFromFile(path string) error
	LoadFromEnv() error
	Validate() error
}

func Load(conf ConfigLoader, paths []string) error {
	var err error
	for _, path := range paths {
		err = conf.LoadFromFile(path)
		if err == nil {
			break
		} else {
			logging.Warning("Failed to load config from %s: %v", path, err)
		}
	}
	err = conf.LoadFromEnv()
	if err != nil {
		logging.Warning("Failed to load config from environment: %v", err)
		return fmt.Errorf("Failed to load config from any path and enivronment")
	}

	return conf.Validate()
}

func LoadJsonConfig(conf any, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("Failed to open the config file %s: %w", path, err)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)

	err = decoder.Decode(&conf)
	if err != nil {
		return fmt.Errorf("Error parsing JSON: %w", err)
	}

	logging.Debug("Loaded config from json: %+v", conf)
	return nil
}
