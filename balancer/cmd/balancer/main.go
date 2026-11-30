package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"balancer/internal/config"
	"balancer/internal/discovery"
	"balancer/internal/handlers"
	pkgconf "pkg/config"
	"pkg/logging"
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
	mux := http.NewServeMux()
	handler.Register(mux)
	server := http.Server{
		Addr:         fmt.Sprintf(":%d", conf.LoadbalancerPort),
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		logging.Info("Starting server on %s", server.Addr)
		server.ListenAndServe()
	}()

	go func() {
		<-stopCh
		logging.Warning("Stopping server")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		server.Shutdown(ctx)
	}()
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	close(stopCh)
}
