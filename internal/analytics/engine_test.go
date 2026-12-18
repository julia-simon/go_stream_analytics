package analytics

import (
	"math"
	"testing"
)

// Синтетика: стабильный поток + выброс; ожидаем детекцию на выбросе при window=50.
func TestZScoreDetectsSpike(t *testing.T) {
	e := NewEngine(50, 2)
	for i := 0; i < 50; i++ {
		e.Push(100)
	}
	res := e.Push(500)
	if !res.IsAnomaly {
		t.Fatalf("expected anomaly on spike, z=%v", res.ZScore)
	}
}

func TestRollingAverageAccuracy(t *testing.T) {
	e := NewEngine(50, 2)
	const target = 120.0
	for i := 0; i < 50; i++ {
		e.Push(target)
	}
	res := e.Snapshot()
	errPct := math.Abs(res.SmoothedRPS-target) / target * 100
	if errPct > 0.01 {
		t.Fatalf("rolling avg error %.4f%%, want <0.01%%", errPct)
	}
}

// False positive rate на стабильном шуме (±5%): должен быть < 10% на 200 точках после прогрева.
func TestFalsePositiveRateStableNoise(t *testing.T) {
	e := NewEngine(50, 2)
	anomalies := 0
	const n = 250
	for i := 0; i < n; i++ {
		v := 100.0
		if i%2 == 0 {
			v = 102
		} else {
			v = 98
		}
		if i < 50 {
			e.Push(v)
			continue
		}
		if e.Push(v).IsAnomaly {
			anomalies++
		}
	}
	tested := n - 50
	fpr := float64(anomalies) / float64(tested) * 100
	t.Logf("False positive rate: %.2f%% (%d/%d)", fpr, anomalies, tested)
	if fpr >= 10 {
		t.Fatalf("false positive rate %.2f%%, want < 10%%", fpr)
	}
}

// Прогноз «среднее по окну» vs факт для следующей точки — точность > 70% на тренде.
func TestForecastAccuracyTrend(t *testing.T) {
	e := NewEngine(50, 2)
	hits := 0
	total := 0
	for i := 0; i < 120; i++ {
		actual := float64(50 + i)
		if i >= 50 {
			pred := e.Snapshot().SmoothedRPS
			err := math.Abs(pred-actual) / actual
			if err <= 0.3 {
				hits++
			}
			total++
		}
		e.Push(actual)
	}
	acc := float64(hits) / float64(total) * 100
	t.Logf("Forecast accuracy: %.2f%% (%d/%d within 30%% relative error)", acc, hits, total)
	if acc <= 70 {
		t.Fatalf("forecast accuracy %.2f%%, want > 70%%", acc)
	}
}
