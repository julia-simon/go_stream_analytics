package pipeline

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"simple-service/internal/analytics"
	"simple-service/internal/metrics"
	"simple-service/internal/models"
	"simple-service/internal/store"
)

type Job struct {
	Metric models.Metric
}

// Pipeline — канал + goroutine-воркеры для аналитики и Redis.
type Pipeline struct {
	engine *analytics.Engine
	redis  *store.Redis
	log    *slog.Logger
	jobs   chan Job
	wg     sync.WaitGroup
	once   sync.Once

	pendingCache atomic.Pointer[models.Metric]
	cacheStop    chan struct{}
	cacheDone    chan struct{}

	recentAnomaly int
	recentTotal   int
	recentMu      sync.Mutex
}

func New(engine *analytics.Engine, redis *store.Redis, log *slog.Logger, queue int, workers int) *Pipeline {
	if queue < 256 {
		queue = 4096
	}
	if workers < 1 {
		workers = 2
	}
	p := &Pipeline{
		engine:    engine,
		redis:     redis,
		log:       log,
		jobs:      make(chan Job, queue),
		cacheStop: make(chan struct{}),
		cacheDone: make(chan struct{}),
	}
	p.wg.Add(workers)
	for i := 0; i < workers; i++ {
		go p.worker()
	}
	go p.cacheLoop()
	return p
}

func (p *Pipeline) Submit(m models.Metric) bool {
	select {
	case p.jobs <- Job{Metric: m}:
		return true
	default:
		return false
	}
}

func (p *Pipeline) worker() {
	defer p.wg.Done()
	for job := range p.jobs {
		p.process(job.Metric)
	}
}

func (p *Pipeline) process(m models.Metric) {
	res := p.engine.Push(m.RPS)
	metrics.RollingRPS.Set(res.SmoothedRPS)
	metrics.IngestedMetrics.Inc()

	p.recentMu.Lock()
	p.recentTotal++
	if res.IsAnomaly {
		p.recentAnomaly++
		metrics.AnomaliesTotal.Inc()
	}
	if p.recentTotal >= 100 {
		rate := float64(p.recentAnomaly) / float64(p.recentTotal)
		metrics.AnomalyRate.Set(rate)
		p.recentAnomaly = 0
		p.recentTotal = 0
	}
	p.recentMu.Unlock()

	if p.redis != nil {
		p.pendingCache.Store(&m)
	}
}

func (p *Pipeline) cacheLoop() {
	defer close(p.cacheDone)
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-p.cacheStop:
			p.flushCache()
			return
		case <-ticker.C:
			p.flushCache()
		}
	}
}

func (p *Pipeline) flushCache() {
	m := p.pendingCache.Swap(nil)
	if m == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := p.redis.SaveLatest(ctx, *m, 30*time.Minute); err != nil {
		p.pendingCache.CompareAndSwap(nil, m)
		p.log.Warn("redis save", "err", err)
	}
}

func (p *Pipeline) Shutdown(ctx context.Context) {
	p.once.Do(func() {
		close(p.jobs)
		go func() {
			p.wg.Wait()
			close(p.cacheStop)
		}()
	})
	select {
	case <-p.cacheDone:
	case <-ctx.Done():
	}
}

func (p *Pipeline) Engine() *analytics.Engine {
	return p.engine
}
