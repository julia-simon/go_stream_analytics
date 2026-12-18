package handlers

import (
	"encoding/json"
	"net/http"

	"simple-service/internal/models"
	"simple-service/internal/pipeline"
	"simple-service/internal/store"
)

type API struct {
	pipe  *pipeline.Pipeline
	redis *store.Redis
}

func New(pipe *pipeline.Pipeline, redis *store.Redis) *API {
	return &API{pipe: pipe, redis: redis}
}

func (a *API) Ingest(w http.ResponseWriter, r *http.Request) {
	var m models.Metric
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := m.Normalize(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !a.pipe.Submit(m) {
		writeErr(w, http.StatusServiceUnavailable, "pipeline queue full")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}

func (a *API) Analyze(w http.ResponseWriter, r *http.Request) {
	res := a.pipe.Engine().Snapshot()
	writeJSON(w, http.StatusOK, res)
}

func (a *API) Latest(w http.ResponseWriter, r *http.Request) {
	if a.redis == nil {
		writeErr(w, http.StatusServiceUnavailable, "redis disabled")
		return
	}
	m, err := a.redis.GetLatest(r.Context())
	if err != nil {
		writeErr(w, http.StatusNotFound, "no cached metric")
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (a *API) Health(w http.ResponseWriter, r *http.Request) {
	if a.redis != nil {
		if err := a.redis.Ping(r.Context()); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "degraded", "redis": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}