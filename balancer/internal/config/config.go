package config

import (
	"fmt"
	"os"
	"strconv"

	"pkg/config"
	"pkg/logging"

	"balancer/internal/strategy"
)

type Config struct {
	BackendName        string `json:"backendname"`
	BackendPort        int    `json:"backendport"`
	LoadbalancerPort   int    `json:"loadbalancerport"`
	LoadbalancerMethod string `json:"loadbalancermethod"`
	LogLevel           string `json:"loglevel"`
}

func (conf *Config) LoadFromFile(path string) error {

	err := config.LoadJsonConfig(conf, path)
	if err != nil {
		return fmt.Errorf("Config loading error: %w", err)
	}
	return nil
}

func (conf *Config) LoadFromEnv() error {
	backendName, ok := os.LookupEnv("BACKEND_NAME")
	if ok {
		logging.Debug("Seting BackendName from environment")
		conf.BackendName = backendName
	}

	backendPortStr, ok := os.LookupEnv("BACKEND_PORT")
	if ok {
		backendPort, err := strconv.Atoi(backendPortStr)
		if err != nil {
			return fmt.Errorf("found BACKEND_PORT = %s but could not convert to int", backendPortStr)
		}
		logging.Debug("setting backendport from environment")
		conf.BackendPort = backendPort
	}

	loadbalancerPortStr, ok := os.LookupEnv("LOADBALANCER_PORT")
	if ok {
		loadbalancerPort, err := strconv.Atoi(loadbalancerPortStr)
		if err != nil {
			return fmt.Errorf("found LOADBALANCER_PRT = %s but could not convert to int", loadbalancerPortStr)
		}
		logging.Debug("setting loadbalancerport from environment")
		conf.LoadbalancerPort = loadbalancerPort
	}

	loadbalancerMethod, ok := os.LookupEnv("LOADBALANCER_METHOD")
	if ok {
		logging.Debug("setting loadbalancemethod from environment")
		conf.LoadbalancerMethod = loadbalancerMethod
	}

	logLevel, ok := os.LookupEnv("LOG_LEVEL")
	if ok {
		logging.Debug("setting log level from environment")
		conf.LogLevel = logLevel
	}

	return nil
}

func (conf *Config) Validate() error {
	ok := strategy.IsValid(conf.LoadbalancerMethod)
	valid := true
	if !ok {
		logging.Error("Invalid strategy %s", conf.LoadbalancerMethod)
		valid = false
	}
	if conf.BackendName == "" {
		logging.Error("BackendName not set but required")
		valid = false
	}
	if conf.BackendPort == 0 {
		logging.Error("BackendPort not set but required")
		valid = false
	}
	if conf.LoadbalancerPort == 0 {
		logging.Error("LoadbalancerPort not set but required")
		valid = false
	}

	if !valid {
		return fmt.Errorf("Required config values not set %v", conf)
	}
	return nil
}
