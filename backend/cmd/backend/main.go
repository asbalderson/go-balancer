package main

import (
	"os"

	pkgconf "pkg/config"
	"pkg/logging"
	"pkg/server"

	"backend/internal/config"
	"backend/internal/handlers"
)

func main() {
	paths := []string{
		"/etc/backend/config.json",
		"config.json",
	}
	conf := &config.Config{}
	err := pkgconf.Load(conf, paths)
	if err != nil {
		logging.Error("Failed to load the config %v", err)
		os.Exit(1)
	}

	if conf.LogLevel != "" {
		err := logging.SetLogLevel(conf.LogLevel)
		if err != nil {
			logging.Error("invalid log level %s", conf.LogLevel)
			os.Exit(1)
		}
	}

	handler := handlers.NewServiceHandler()
	err = server.Run(handler, conf.Port)
	if err != nil {
		logging.Error("server launch failed: %v", err)
		os.Exit(1)
	}
}
