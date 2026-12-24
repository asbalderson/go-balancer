package main

import (
	"os"

	pkgconf "pkg/config"
	"pkg/logging"
	"pkg/server"

	"balancer/internal/config"
	"balancer/internal/discovery"
	"balancer/internal/handlers"
)

func main() {
	paths := []string{
		"/etc/balancer/config.json",
		"config.json",
	}
	conf := &config.Config{}
	// consider a kubeconf config value for running locally.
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

	logging.Debug("Loaded the config from main: %v", conf)

	stopCh := make(chan struct{})
	defer close(stopCh)

	factory, err := discovery.GetBackendFactory("")
	if err != nil {
		logging.Error("Failed to create backend factory: %v", err)
		os.Exit(1)
	}
	backends := discovery.GetBackends(factory, conf.BackendName)
	factory.Start(stopCh)
	// consider using cache.WaitForCacheSync(stopCh, endpointInformer.HasSynced) so you can capture bool out for errors
	factory.WaitForCacheSync(stopCh)

	handler := handlers.NewBalanceHandler(conf.BackendName, conf.BackendPort, conf.LoadbalancerPort, conf.LoadbalancerMethod, backends)

	err = server.Run(handler, conf.LoadbalancerPort)
	if err != nil {
		logging.Error("server launch failed: %v", err)
		os.Exit(1)
	}

}
