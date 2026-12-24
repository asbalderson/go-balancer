package responseutil

import (
	"encoding/json"
	"net/http"
	"os"

	"pkg/logging"
)

func PodIP() string {
	podip, ok := os.LookupEnv("POD_IP")
	if !ok {
		logging.Warning("POD_IP not found, using 127.0.0.1")
		podip = "127.0.0.1"
	}
	return podip
}

func PodName() string {
	podname, ok := os.LookupEnv("POD_NAME")
	if !ok {
		hostname, err := os.Hostname()
		if err != nil {
			hostname = "unknown"
			logging.Warning("Unable to determine pod name, using unknown")
		}
		podname = hostname
	}
	return podname
}

func ServiceName() string {
	servicename, ok := os.LookupEnv("SERVICE_NAME")
	if !ok {
		servicename = "unknown"
		logging.Warning("unable to determine service name, using unknown")
	}
	return servicename
}

func WriteJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// Endcoding errors are uncommon so we just log the error. I bet they never happen
	// with this code
	if err := json.NewEncoder(w).Encode(data); err != nil {
		logging.Error("Failed to encode respoonse json: %v", err)
	}
}
