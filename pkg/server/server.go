package server

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"pkg/logging"
	"pkg/responseutil"
)

type RouteRegistrar interface {
	Register(mux *http.ServeMux)
}

func Run(reg RouteRegistrar, serviceName string, port int) error {
	mux := http.NewServeMux()

	startTime := time.Now().Format(time.RFC3339)
	detailer, ok := reg.(StatusDetailer)
	status := func(w http.ResponseWriter, r *http.Request) {
		serverStatus := getStatus(serviceName, startTime)
		if ok {
			serverStatus.Details = detailer.StatusDetails()
		}
		responseutil.WriteJSON(w, http.StatusOK, serverStatus)
	}
	mux.HandleFunc("/status", status)
	reg.Register(mux)
	s := http.Server{
		Addr:         fmt.Sprintf(":%d", port),
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	errCh := make(chan error, 1)

	go func() {
		logging.Info("Starting server on %s", s.Addr)
		errCh <- s.ListenAndServe()
	}()

	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errCh:
		logging.Error("Server crashed %v", err)
		return err
	case sig := <-shutdown:
		logging.Info("Server shutting down %v", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return s.Shutdown(ctx)
	}
}
