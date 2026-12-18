package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/mux"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	HTTPRequests = promauto.NewCounterVec(
		prometheus.CounterOpts{Name: "http_requests_total", Help: "HTTP requests"},
		[]string{"method", "endpoint", "status"},
	)
	HTTPDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP latency",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "endpoint"},
	)
	IngestedMetrics = promauto.NewCounter(
		prometheus.CounterOpts{Name: "ingested_metrics_total", Help: "Accepted metric points"},
	)
	AnomaliesTotal = promauto.NewCounter(
		prometheus.CounterOpts{Name: "analytics_anomalies_total", Help: "Detected anomalies (z-score)"},
	)
	RollingRPS = promauto.NewGauge(
		prometheus.GaugeOpts{Name: "analytics_rolling_rps", Help: "Rolling average RPS"},
	)
	AnomalyRate = promauto.NewGauge(
		prometheus.GaugeOpts{Name: "analytics_anomaly_rate", Help: "Share of last window flagged anomaly (0-1)"},
	)
)

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) {
	w.code = code
	w.ResponseWriter.WriteHeader(code)
}

func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(sw, r)
		ep := routeTemplate(r)
		HTTPRequests.WithLabelValues(r.Method, ep, strconv.Itoa(sw.code)).Inc()
		HTTPDuration.WithLabelValues(r.Method, ep).Observe(time.Since(start).Seconds())
	})
}

func routeTemplate(r *http.Request) string {
	if route := mux.CurrentRoute(r); route != nil {
		if tpl, err := route.GetPathTemplate(); err == nil {
			return tpl
		}
	}
	return r.URL.Path
}