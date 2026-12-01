package handlers

import (
	"encoding/json"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	"pkg/logging"
)

type StatusResponse struct {
	PodName     string `json:"podname"`
	PodIP       string `json:"podip"`
	ServiceName string `json:"servicename"`
	StartTime   string `json:"starttime"`
}

type PingResponse struct {
	ServiceName string `json:"servicename"`
	Timestamp   string `json:"timestamp"`
	Count       int64  `json:"count"`
	PodName     string `json:"podname"`
}

type ServiceHandler struct {
	ServiceName string
	StartTime   string
	Count       int64
}

func getPodName() string {
	podname, ok := os.LookupEnv("POD_NAME")
	if !ok {
		hostname, err := os.Hostname()
		if err != nil {
			hostname = "unknown"
			logging.Warning("Failed to get any pod name. Using unknown")
		}
		podname = hostname
	}
	return podname
}

func NewServiceHandler(serviceName string) *ServiceHandler {
	return &ServiceHandler{
		ServiceName: serviceName,
		StartTime:   time.Now().Format(time.RFC3339),
	}
}

func (s *ServiceHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("/status", s.status)
	mux.HandleFunc("/ping", s.ping)
}

func (s *ServiceHandler) status(w http.ResponseWriter, r *http.Request) {
	logging.Debug("Recieved status request")
	podname := getPodName()

	podip, ok := os.LookupEnv("POD_IP")
	if !ok {
		podip = "127.0.0.1"
	}

	response := StatusResponse{
		PodName:     podname,
		PodIP:       podip,
		ServiceName: s.ServiceName,
		StartTime:   s.StartTime,
	}
	logging.Debug("Sending status: %v", response)
	writeJSON(w, http.StatusOK, response)
}

func (s *ServiceHandler) ping(w http.ResponseWriter, r *http.Request) {
	logging.Debug("Recieved ping request")
	count := atomic.AddInt64(&s.Count, 1)
	response := PingResponse{
		ServiceName: s.ServiceName,
		PodName:     getPodName(),
		Timestamp:   time.Now().Format(time.RFC3339),
		Count:       count,
	}
	logging.Debug("Sending ping: %v", response)
	writeJSON(w, http.StatusOK, response)
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// Endcoding errors are uncommon so we just log the error. I bet they never happen
	// with this code
	if err := json.NewEncoder(w).Encode(data); err != nil {
		logging.Error("Failed to encode respoonse json: %v", err)
	}
}
