package analytics

import (
	"math"
	"sync"

	"simple-service/internal/models"
)

const defaultWindow = 50

// Engine — rolling average и z-score на sliding window (чистый Go).
type Engine struct {
	mu        sync.RWMutex
	window    int
	zThreshold float64
	values    []float64
	cap       int
}

func NewEngine(window int, zThreshold float64) *Engine {
	if window < 2 {
		window = defaultWindow
	}
	if zThreshold <= 0 {
		zThreshold = 2
	}
	return &Engine{
		window:     window,
		zThreshold: zThreshold,
		cap:        window,
		values:     make([]float64, 0, window),
	}
}

func (e *Engine) Window() int {
	return e.window
}

func (e *Engine) Push(rps float64) models.AnalyzeResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.values = append(e.values, rps)
	if len(e.values) > e.cap {
		e.values = e.values[len(e.values)-e.cap:]
	}

	n := len(e.values)
	mean := e.meanUnlocked()
	std := e.stdUnlocked(mean)
	z := 0.0
	isAnomaly := false
	if n >= e.window && std > 1e-9 {
		z = (rps - mean) / std
		if math.Abs(z) > e.zThreshold {
			isAnomaly = true
		}
	}

	return models.AnalyzeResult{
		SmoothedRPS: mean,
		ZScore:      z,
		IsAnomaly:   isAnomaly,
		WindowSize:  e.window,
		Samples:     n,
		LastRPS:     rps,
	}
}

func (e *Engine) Snapshot() models.AnalyzeResult {
	e.mu.RLock()
	defer e.mu.RUnlock()

	n := len(e.values)
	if n == 0 {
		return models.AnalyzeResult{WindowSize: e.window}
	}
	last := e.values[n-1]
	mean := e.meanUnlocked()
	std := e.stdUnlocked(mean)
	z := 0.0
	isAnomaly := false
	if n >= e.window && std > 1e-9 {
		z = (last - mean) / std
		if math.Abs(z) > e.zThreshold {
			isAnomaly = true
		}
	}
	return models.AnalyzeResult{
		SmoothedRPS: mean,
		ZScore:      z,
		IsAnomaly:   isAnomaly,
		WindowSize:  e.window,
		Samples:     n,
		LastRPS:     last,
	}
}

func (e *Engine) meanUnlocked() float64 {
	if len(e.values) == 0 {
		return 0
	}
	var sum float64
	for _, v := range e.values {
		sum += v
	}
	return sum / float64(len(e.values))
}

func (e *Engine) stdUnlocked(mean float64) float64 {
	n := len(e.values)
	if n < 2 {
		return 0
	}
	var sumSq float64
	for _, v := range e.values {
		d := v - mean
		sumSq += d * d
	}
	return math.Sqrt(sumSq / float64(n))
}