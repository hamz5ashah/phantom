// Package monitor samples the host only when the local dashboard requests it.
package monitor

import (
	"math"
	"sync"
	"time"
)

// Nil readings are unavailable, distinct from an idle device.
type Snapshot struct {
	CPU   *float64 `json:"cpu_percent"`
	GPU   *float64 `json:"gpu_percent"`
	Used  uint64   `json:"ram_used_bytes"`
	Total uint64   `json:"ram_total_bytes"`
}

type cpuTimes struct{ total, idle uint64 }

func percent(n float64) *float64 {
	if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return nil
	}
	n = math.Min(n, 100)
	return &n
}

func utilization(prev, now cpuTimes) *float64 {
	if prev.total == 0 || now.total <= prev.total || now.idle < prev.idle {
		return nil
	}
	total, idle := now.total-prev.total, now.idle-prev.idle
	if idle > total {
		return nil
	}
	return percent(100 * float64(total-idle) / float64(total))
}

// Share one sample across open tabs. No timer or GPU process runs while idle.
type Monitor struct {
	mu       sync.Mutex
	at       time.Time
	last     cpuTimes
	snapshot Snapshot
	platform platformReader
}

func (m *Monitor) Read() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	elapsed := time.Since(m.at)
	if elapsed < time.Second {
		return m.snapshot
	}
	cpu, total, available := systemStats()
	var s Snapshot
	if total > 0 && available <= total {
		s.Total = total
		s.Used = total - available
	}
	if elapsed < 10*time.Second {
		s.CPU = utilization(m.last, cpu)
	}
	m.last = cpu
	s.GPU = m.platform.gpu(elapsed)
	m.at = time.Now()
	m.snapshot = s
	return s
}
