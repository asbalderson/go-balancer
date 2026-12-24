package handlers

import (
	"net/http"
	"sync/atomic"
	"time"

	"pkg/logging"
	"pkg/responseutil"
)

type PingResponse struct {
	ServiceName string `json:"servicename"`
	Timestamp   string `json:"timestamp"`
	Count       int64  `json:"count"`
	PodName     string `json:"podname"`
}

type ServiceHandler struct {
	Count int64
}

func NewServiceHandler() *ServiceHandler {
	return &ServiceHandler{}
}

func (s *ServiceHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("/ping", s.ping)
}

func (s *ServiceHandler) ping(w http.ResponseWriter, r *http.Request) {
	logging.Debug("Recieved ping request")
	count := atomic.AddInt64(&s.Count, 1)
	response := PingResponse{
		ServiceName: responseutil.ServiceName(),
		PodName:     responseutil.PodName(),
		Timestamp:   time.Now().Format(time.RFC3339),
		Count:       count,
	}
	logging.Debug("Sending ping: %v", response)
	responseutil.WriteJSON(w, http.StatusOK, response)
}
