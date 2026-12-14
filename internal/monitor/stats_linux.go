package monitor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type platformReader struct{}

func parseCPU(line string) cpuTimes {
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return cpuTimes{}
	}
	var ticks cpuTimes
	// Guest time is already included in user/nice. Exclude it from the sum.
	for i, field := range fields[1:min(len(fields), 9)] {
		n, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			return cpuTimes{}
		}
		ticks.total += n
		if i == 3 || i == 4 {
			ticks.idle += n
		}
	}
	return ticks
}

func parseMemory(data string) (uint64, uint64) {
	var total, avail uint64
	var found bool
	for _, line := range strings.Split(data, "\n") {
		f := strings.Fields(line)
		if len(f) != 3 || f[2] != "kB" || (f[0] != "MemTotal:" && f[0] != "MemAvailable:") {
			continue
		}
		n, err := strconv.ParseUint(f[1], 10, 64)
		if err != nil {
			return 0, 0
		}
		if f[0] == "MemTotal:" {
			total = n * 1024
		} else {
			avail = n * 1024
			found = true
		}
	}
	if !found || avail > total {
		return 0, 0
	}
	return total, avail
}

func systemStats() (cpuTimes, uint64, uint64) {
	data, _ := os.ReadFile("/proc/stat")
	line, _, _ := strings.Cut(string(data), "\n")
	mem, _ := os.ReadFile("/proc/meminfo")
	total, available := parseMemory(string(mem))
	return parseCPU(line), total, available
}

func peakGPU(values []string) *float64 {
	var best *float64
	for _, raw := range values {
		n, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if err == nil && n >= 0 && n <= 100 && (best == nil || n > *best) {
			best = percent(n)
		}
	}
	return best
}

func (*platformReader) gpu(_ time.Duration) *float64 {
	var values []string
	paths, _ := filepath.Glob("/sys/class/drm/card[0-9]*/device/gpu_busy_percent")
	for _, path := range paths {
		if buf, err := os.ReadFile(path); err == nil {
			values = append(values, string(buf))
		}
	}
	// Use the driver utility only when already installed, never fetch a dependency.
	const smi = "/usr/bin/nvidia-smi"
	if _, err := os.Stat(smi); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 900*time.Millisecond)
		defer cancel()
		out, err := exec.CommandContext(ctx, smi, "--query-gpu=utilization.gpu", "--format=csv,noheader,nounits").Output()
		if err == nil {
			values = append(values, strings.Split(string(out), "\n")...)
		}
	}
	return peakGPU(values)
}
