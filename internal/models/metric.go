package models

import (
	"fmt"
	"time"
)

// Metric — точка потока IoT/API (как в ТЗ: timestamp, CPU, RPS).
type Metric struct {
	Timestamp int64   `json:"timestamp"`
	CPU       float64 `json:"cpu"`
	RPS       float64 `json:"rps"`
}

func (m *Metric) Normalize() error {
	if m.Timestamp == 0 {
		m.Timestamp = time.Now().UnixMilli()
	}
	if m.RPS < 0 || m.CPU < 0 {
		return fmt.Errorf("cpu and rps must be non-negative")
	}
	if m.CPU > 100 {
		return fmt.Errorf("cpu must be <= 100")
	}
	return nil
}

// AnalyzeResult — ответ /analyze.
type AnalyzeResult struct {
	SmoothedRPS float64 `json:"smoothed_rps"`
	ZScore      float64 `json:"z_score"`
	IsAnomaly   bool    `json:"is_anomaly"`
	WindowSize  int     `json:"window_size"`
	Samples     int     `json:"samples"`
	LastRPS     float64 `json:"last_rps"`
}