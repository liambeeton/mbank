package observability

import (
	"sync"
	"time"

	"google.golang.org/grpc/codes"
)

type Metrics struct {
	mu      sync.Mutex
	methods map[string]*methodMetrics
}

type Snapshot struct {
	Methods map[string]MethodSnapshot
}

type MethodSnapshot struct {
	Started      int64
	Completed    int64
	InFlight     int64
	TotalLatency time.Duration
	ByCode       map[string]int64
}

type methodMetrics struct {
	started      int64
	completed    int64
	inFlight     int64
	totalLatency time.Duration
	byCode       map[string]int64
}

func NewMetrics() *Metrics {
	return &Metrics{
		methods: make(map[string]*methodMetrics),
	}
}

func (m *Metrics) Start(method string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	metrics := m.getOrCreate(method)
	metrics.started++
	metrics.inFlight++
}

func (m *Metrics) Finish(method string, code codes.Code, duration time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()

	metrics := m.getOrCreate(method)
	if metrics.inFlight > 0 {
		metrics.inFlight--
	}
	metrics.completed++
	metrics.totalLatency += duration
	metrics.byCode[code.String()]++
}

func (m *Metrics) Snapshot() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()

	methods := make(map[string]MethodSnapshot, len(m.methods))
	for method, metrics := range m.methods {
		byCode := make(map[string]int64, len(metrics.byCode))
		for code, count := range metrics.byCode {
			byCode[code] = count
		}

		methods[method] = MethodSnapshot{
			Started:      metrics.started,
			Completed:    metrics.completed,
			InFlight:     metrics.inFlight,
			TotalLatency: metrics.totalLatency,
			ByCode:       byCode,
		}
	}

	return Snapshot{Methods: methods}
}

func (m *Metrics) getOrCreate(method string) *methodMetrics {
	metrics, ok := m.methods[method]
	if ok {
		return metrics
	}

	metrics = &methodMetrics{
		byCode: make(map[string]int64),
	}
	m.methods[method] = metrics

	return metrics
}
