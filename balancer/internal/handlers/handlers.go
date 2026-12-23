package handlers

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sync"
	"time"

	"pkg/logging"
	"pkg/responseutil"

	"balancer/internal/discovery"
	"balancer/internal/strategy"
)

/* type StatusResponse struct {
	PodName            string `json:"podname"`
	PodIP              string `json:"podip"`
	BackendName        string `json:"servicename"`
	BackendPort        int    `json:"backendport"`
	LoadbalancerPort   int    `json:"loadbalancerport"`
	LoadbalancerMethod string `json:"loadbalancermethod"`
	ConnectedHosts     int    `json:"connectedhosts"`
	StartTime          string `json:"starttime"`
}
*/

type NextResponse struct {
	NextHost string `json:"nexthost"`
}

type BalanceHandler struct {
	BackendName        string
	BackendPort        int
	LoadbalancerPort   int
	LoadbalancerMethod string
	StartTime          string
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
		StartTime:          time.Now().Format(time.RFC3339),
		Backends:           backends,
		Strategy:           strategy.NewStrategy(loadbalancerMethod),
	}
	bh.createProxy()
	return bh
}

func (bh *BalanceHandler) selectBackend(requests int) discovery.Backend {
	return bh.Strategy.Next(bh.Backends.GetAll(), requests)
}

func (bh *BalanceHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("/next-backend", bh.nextBackend)
	mux.Handle("/", bh.Proxy)
}

func (bh *BalanceHandler) nextBackend(w http.ResponseWriter, r *http.Request) {
	bh.mu.RLock()
	requests := bh.Requests
	bh.mu.RUnlock()
	backend := bh.selectBackend(requests)

	host := fmt.Sprintf("%s:%d", backend.Address, bh.BackendPort)

	next := NextResponse{
		NextHost: host,
	}
	responseutil.WriteJSON(w, http.StatusOK, next)
}

func (bh *BalanceHandler) createProxy() {
	bh.Proxy = &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			bh.mu.Lock()
			bh.Requests++
			requests := bh.Requests
			bh.mu.Unlock()
			backend := bh.selectBackend(requests)
			host := fmt.Sprintf("%s:%d", backend.Address, bh.BackendPort)
			url, err := url.Parse(fmt.Sprintf("http://%s", host))
			if err != nil {
				logging.Error("Failed to parse the url from %v", host)
				//TODO do something since the next part of the code will fail if we dont break or exit
			}
			pr.SetURL(url)
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			logging.Error("Proxy error: %v", err)
			w.WriteHeader(http.StatusBadGateway)
		},
	}
}
