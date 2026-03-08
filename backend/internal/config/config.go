package config

import (
	"fmt"
	"os"
	"strconv"

	"pkg/config"
	"pkg/logging"
)

type Config struct {
	LogLevel    string `json:"loglevel"`
	Port        int    `json:"port"`
	ServiceName string `json:"name"`
}

func (conf *Config) LoadFromEnv() error {
	logLevel, ok := os.LookupEnv("LOG_LEVEL")
	if ok {
		logging.Debug("Setting log level from environment")
		conf.LogLevel = logLevel
	}

	serviceName, ok := os.LookupEnv("SERVICE_NAME")
	if ok {
		logging.Debug("Setting service name from environment")
		conf.ServiceName = serviceName
	}
	portStr, ok := os.LookupEnv("SERVICE_PORT")
	if ok {
		port, err := strconv.Atoi(portStr)
		if err != nil {
			return fmt.Errorf("Found SERVICE_PORT = %s set but could not convert an int", portStr)
		}
		logging.Debug("Setting port from environment")
		conf.Port = port
	}
	logging.Debug("Loaded config from the Environment: %+v", conf)
	return nil
}

func (conf *Config) LoadFromFile(path string) error {
	err := config.LoadJsonConfig(conf, path)
	if err != nil {
		return fmt.Errorf("Config loading error: %w", err)
	}
	return nil
}

func (conf *Config) Validate() error {
	valid := true
	if conf.Port == 0 {
		logging.Error("Port Required, but unset")
		valid = false
	}
	if conf.ServiceName == "" {
		logging.Error("SeriveName required, but unset")
		valid = false
	}
	if !valid {
		return fmt.Errorf("Required config values not set: %v", conf)
	}
	return nil
}
