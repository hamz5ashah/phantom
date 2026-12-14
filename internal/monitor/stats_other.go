//go:build !linux && !windows

package monitor

import "time"

type platformReader struct{}

func systemStats() (cpuTimes, uint64, uint64)      { return cpuTimes{}, 0, 0 }
func (*platformReader) gpu(time.Duration) *float64 { return nil }
