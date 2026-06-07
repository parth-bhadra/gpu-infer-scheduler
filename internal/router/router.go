package router

import (
	"context"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"
)

type Backend struct {
	Address    string
	NodeName   string
	ModelName  string
	Healthy    bool
	AvgLatency time.Duration
	ActiveReqs int64
}

type Router struct {
	mu       sync.RWMutex
	backends map[string]*Backend
	strategy RoutingStrategy
}

type RoutingStrategy int

const (
	RoundRobin RoutingStrategy = iota
	LatencyAware
	LeastLoaded
)

func New(strategy RoutingStrategy) *Router {
	return &Router{
		backends: make(map[string]*Backend),
		strategy: strategy,
	}
}

func (r *Router) AddBackend(b *Backend) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.backends[b.Address] = b
}

func (r *Router) RemoveBackend(address string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.backends, address)
}

func (r *Router) MarkUnhealthy(address string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if b, ok := r.backends[address]; ok {
		b.Healthy = false
	}
}

func (r *Router) Route(_ context.Context, modelName string) (*Backend, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	candidates := r.filterByModel(modelName)
	if len(candidates) == 0 {
		return nil, fmt.Errorf("no healthy backends for model %s", modelName)
	}

	switch r.strategy {
	case LatencyAware:
		return r.selectByLatency(candidates), nil
	case LeastLoaded:
		return r.selectLeastLoaded(candidates), nil
	default:
		return r.selectRoundRobin(candidates), nil
	}
}

func (r *Router) filterByModel(modelName string) []*Backend {
	var result []*Backend
	for _, b := range r.backends {
		if b.ModelName == modelName && b.Healthy {
			result = append(result, b)
		}
	}
	return result
}

func (r *Router) selectByLatency(candidates []*Backend) *Backend {
	var best *Backend
	minLatency := time.Duration(math.MaxInt64)
	for _, b := range candidates {
		if b.AvgLatency < minLatency {
			minLatency = b.AvgLatency
			best = b
		}
	}
	return best
}

func (r *Router) selectLeastLoaded(candidates []*Backend) *Backend {
	var best *Backend
	minReqs := int64(math.MaxInt64)
	for _, b := range candidates {
		reqs := atomic.LoadInt64(&b.ActiveReqs)
		if reqs < minReqs {
			minReqs = reqs
			best = b
		}
	}
	return best
}

var rrCounter uint64

func (r *Router) selectRoundRobin(candidates []*Backend) *Backend {
	idx := atomic.AddUint64(&rrCounter, 1) % uint64(len(candidates))
	return candidates[idx]
}

func (r *Router) HealthyBackendCount(modelName string) int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.filterByModel(modelName))
}
