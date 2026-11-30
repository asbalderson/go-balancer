package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"backend/internal/config"
	"backend/internal/handlers"
	pkgconf "pkg/config"
	"pkg/logging"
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

	stopCh := make(chan struct{})

	handler := handlers.NewServiceHandler(conf.ServiceName)

	mux := http.NewServeMux()
	handler.Register(mux)
	server := http.Server{
		Addr:         fmt.Sprintf(":%d", conf.Port),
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
