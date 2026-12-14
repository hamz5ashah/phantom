package monitor

import (
	"runtime"
	"testing"
	"time"
)

func TestCPUIntervals(t *testing.T) {
	prev := cpuTimes{100, 60}
	for _, tc := range []struct {
		now  cpuTimes
		want float64
	}{
		{cpuTimes{200, 135}, 25}, {cpuTimes{200, 160}, 0}, {cpuTimes{200, 60}, 100},
	} {
		if got := utilization(prev, tc.now); got == nil || *got != tc.want {
			t.Errorf("%v: expected %v", tc.now, tc.want)
		}
	}
	for _, now := range []cpuTimes{prev, {50, 40}, {101, 70}, {200, 40}} {
		if utilization(prev, now) != nil {
			t.Errorf("invalid interval %v", now)
		}
	}
}

func TestHostReadings(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip("unsupported host")
	}
	var m Monitor
	m.Read()
	time.Sleep(1100 * time.Millisecond)
	s := m.Read()
	if s.CPU == nil || *s.CPU < 0 || *s.CPU > 100 || s.Total == 0 || s.Used > s.Total {
		t.Fatalf("invalid system readings: %+v", s)
	}
	if s.GPU != nil && (*s.GPU < 0 || *s.GPU > 100) {
		t.Fatalf("invalid GPU reading: %v", *s.GPU)
	}
	if m.Read() != s {
		t.Fatal("multiple clients did not reuse the sample")
	}
	t.Logf("CPU %.2f%% RAM %d / %d bytes, GPU counters available: %t", *s.CPU, s.Used, s.Total, s.GPU != nil)
}
