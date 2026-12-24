package server

import "pkg/responseutil"

type StatusResponse struct {
	PodName     string `json:"podname"`
	PodIP       string `json:"podip"`
	ServiceName string `json:"servicename"`
	StartTime   string `json:"starttime"`
	Details     any    `json:"details,omitempty"`
}

type StatusDetailer interface {
	StatusDetails() any
}

func getStatus(serviceName string, startTime string) StatusResponse {
	return StatusResponse{
		PodName:     responseutil.GetPodName(),
		PodIP:       responseutil.GetPodIP(),
		ServiceName: serviceName,
		StartTime:   startTime,
	}
}
