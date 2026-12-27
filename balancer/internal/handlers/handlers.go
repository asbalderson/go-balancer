package handlers

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync"

	"pkg/logging"
	"pkg/responseutil"

	"balancer/internal/discovery"
	"balancer/internal/strategy"
)

type NextResponse struct {
	NextHost string `json:"nexthost"`
}

type BalanceHandler struct {
	BackendName        string
	BackendPort        int
	LoadbalancerPort   int
	LoadbalancerMethod string
	Backends           *discovery.BackendList
	Requests           int
	Strategy           strategy.Strategy
	Proxy              *httputil.ReverseProxy
	mu                 sync.RWMutex
}

func NewBalanceHandler(
	backendName string,
	backendPort int,
	loadbalancerPort int,
	loadbalancerMethod string,
	backends *discovery.BackendList,
) *BalanceHandler {
	bh := &BalanceHandler{
		BackendName:        backendName,
		BackendPort:        backendPort,
		LoadbalancerPort:   loadbalancerPort,
		LoadbalancerMethod: loadbalancerMethod,
		Backends:           backends,
		Strategy:           strategy.NewStrategy(loadbalancerMethod),
	}
	bh.createProxy()
	return bh
}

type BalancerDetails struct {
	BackendName        string `json:"backendname"`
	BackendPort        int    `json:"backendpot"`
	ConnectedHosts     int    `json:"connectedhosts"`
	LoadbalancerPort   int    `json:"loadbalancerport"`
	LoadbalancerMethod string `json:"loadbalancermethod"`
}

func (bh *BalanceHandler) StatusDetails() any {
	return BalancerDetails{
		BackendName:        bh.BackendName,
		BackendPort:        bh.BackendPort,
		ConnectedHosts:     len(bh.Backends.GetAll()),
		LoadbalancerPort:   bh.LoadbalancerPort,
		LoadbalancerMethod: bh.LoadbalancerMethod,
	}
}

func (bh *BalanceHandler) selectBackend(requests int) (discovery.Backend, error) {
	backends := bh.Backends.GetAll()
	if len(backends) == 0 {
		logging.Error("no backends connected")
		return discovery.Backend{}, fmt.Errorf("no backends connected")
	}
	return bh.Strategy.Next(backends, requests), nil
}

func (bh *BalanceHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("/next-backend", bh.nextBackend)
	mux.HandleFunc("/", bh.forward)
}

func (bh *BalanceHandler) nextBackend(w http.ResponseWriter, r *http.Request) {
	bh.mu.RLock()
	requests := bh.Requests
	bh.mu.RUnlock()
	backend, err := bh.selectBackend(requests)
	if err != nil {
		http.Error(w, "error selecting a backend", http.StatusServiceUnavailable)
		return
	}

	host := fmt.Sprintf("%s:%d", backend.Address, bh.BackendPort)

	next := NextResponse{
		NextHost: host,
	}
	responseutil.WriteJSON(w, http.StatusOK, next)
}

type contextKey struct{}

var backendKey = contextKey{}

func withBackend(ctx context.Context, backend discovery.Backend) context.Context {
	return context.WithValue(ctx, backendKey, backend)
}

func backendFromContext(ctx context.Context) (discovery.Backend, bool) {
	backend, ok := ctx.Value(backendKey).(discovery.Backend)
	return backend, ok
}

func (bh *BalanceHandler) forward(w http.ResponseWriter, r *http.Request) {
	// Increment first, so each request has a unique number even on failure.
	bh.mu.Lock()
	bh.Requests++
	requests := bh.Requests
	bh.mu.Unlock()
	// TODO: we figure out and error here if there is no backend
	backend, err := bh.selectBackend(requests)
	if err != nil {
		http.Error(w, "error selecting a backend", http.StatusServiceUnavailable)
		return
	}
	rWithContext := r.WithContext(withBackend(r.Context(), backend))
	bh.Proxy.ServeHTTP(w, rWithContext)
}

func (bh *BalanceHandler) createProxy() {
	bh.Proxy = &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			backend, ok := backendFromContext(pr.In.Context())
			if !ok {
				logging.Error("failed to parse backend from context")
				return
			}
			host := fmt.Sprintf("%s:%d", backend.Address, bh.BackendPort)
			url, err := url.Parse(fmt.Sprintf("http://%s", host))
			if err != nil {
				logging.Error("failed to parse the url from %v", host)
				return
			}
			pr.SetURL(url)
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			logging.Error("proxy error: %v", err)
			w.WriteHeader(http.StatusBadGateway)
		},
	}
}
