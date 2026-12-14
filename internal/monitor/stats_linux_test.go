package monitor

import "testing"

func TestProcReadings(t *testing.T) {
	cpu := parseCPU("cpu 10 20 30 40 5 6 7 8 10 11")
	if cpu.total != 126 || cpu.idle != 45 {
		t.Fatal(cpu)
	}
	if parseCPU("cpu malformed") != (cpuTimes{}) {
		t.Fatal("invalid input")
	}
	total, avail := parseMemory("MemTotal: 4096 kB\nMemFree: 124 kB\nMemAvailable: 2048 kB\n")
	if total != 4<<20 || avail != 2<<20 {
		t.Fatal(total, avail)
	}
	if total, _ := parseMemory("MemTotal: 2048 kB"); total != 0 {
		t.Fatal("missing available memory")
	}
}
func TestMultipleGPUs(t *testing.T) {
	if v := peakGPU([]string{"0", " 56\n", "N/A", "101", "22"}); v == nil || *v != 56 {
		t.Fatal(v)
	}
	if v := peakGPU([]string{"0"}); v == nil || *v != 0 {
		t.Fatal("zero is valid")
	}
	if peakGPU([]string{"NaN", "-1", "N/A"}) != nil {
		t.Fatal("unsupported GPU")
	}
}
