package monitor

import (
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel     = syscall.NewLazyDLL("kernel32.dll")
	getTimes   = kernel.NewProc("GetSystemTimes")
	getMemory  = kernel.NewProc("GlobalMemoryStatusEx")
	pdh        = systemPDH()
	openQuery  = pdh.NewProc("PdhOpenQueryW")
	addCounter = pdh.NewProc("PdhAddEnglishCounterW")
	collect    = pdh.NewProc("PdhCollectQueryData")
	readArray  = pdh.NewProc("PdhGetFormattedCounterArrayW")
	closeQuery = pdh.NewProc("PdhCloseQuery")
)

// Load the system copy, independently of the working directory.
func systemPDH() *syscall.LazyDLL {
	var path [1024]uint16
	n, _, _ := kernel.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&path[0])), uintptr(len(path)))
	if n == 0 || n >= uintptr(len(path)) {
		return nil
	}
	return syscall.NewLazyDLL(syscall.UTF16ToString(path[:n]) + `\pdh.dll`)
}

func systemStats() (cpuTimes, uint64, uint64) {
	var idle, kernelTime, user uint64
	var cpu cpuTimes
	if ok, _, _ := getTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernelTime)), uintptr(unsafe.Pointer(&user))); ok != 0 {
		// Windows includes idle time in the kernel counter.
		cpu = cpuTimes{kernelTime + user, idle}
	}
	var mem struct {
		length, load     uint32
		total, available uint64
		other            [5]uint64
	}
	mem.length = uint32(unsafe.Sizeof(mem))
	if ok, _, _ := getMemory.Call(uintptr(unsafe.Pointer(&mem))); ok == 0 {
		return cpu, 0, 0
	}
	return cpu, mem.total, mem.available
}

// One query per running server. PDH uses two samples for rate counters.
type platformReader struct {
	query, counter uintptr
	retry          time.Time
}

func (p *platformReader) reset() {
	if p.query != 0 {
		closeQuery.Call(p.query)
	}
	p.query, p.counter = 0, 0
	p.retry = time.Now().Add(time.Minute)
}

func (p *platformReader) gpu(elapsed time.Duration) *float64 {
	if time.Now().Before(p.retry) {
		return nil
	}
	first := p.query == 0
	if first {
		if pdh == nil || openQuery.Find() != nil || addCounter.Find() != nil || collect.Find() != nil || readArray.Find() != nil || closeQuery.Find() != nil {
			p.retry = time.Now().Add(time.Minute)
			return nil
		}
		if status, _, _ := openQuery.Call(0, 0, uintptr(unsafe.Pointer(&p.query))); status != 0 {
			p.reset()
			return nil
		}
		path, _ := syscall.UTF16PtrFromString(`\GPU Engine(*)\Utilization Percentage`)
		if status, _, _ := addCounter.Call(p.query, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&p.counter))); status != 0 {
			p.reset()
			return nil
		}
	}
	if status, _, _ := collect.Call(p.query); status != 0 {
		p.reset()
		return nil
	}
	if first || elapsed >= 10*time.Second {
		return nil
	}

	const fmtDouble = 0x200
	const moreData = 0x800007D2
	var size, count uint32
	status, _, _ := readArray.Call(p.counter, fmtDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0)
	if uint32(status) != moreData || size == 0 || size > 16<<20 {
		return nil
	}
	// PDH_FMT_COUNTERVALUE_ITEM_W on x64 and ARM64. PDH stores instance
	// names after the array in the same caller-owned buffer.
	type item struct {
		name   *uint16
		status uint32
		_      uint32
		value  float64
	}
	buf := make([]byte, size)
	start := unsafe.Pointer(&buf[0])
	status, _, _ = readArray.Call(p.counter, fmtDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(start))
	if status != 0 || uintptr(count) > uintptr(len(buf))/unsafe.Sizeof(item{}) {
		return nil
	}
	engines := make(map[string]float64)
	for _, v := range unsafe.Slice((*item)(start), count) {
		if v.status > 1 || v.name == nil || v.value < 0 {
			continue
		}
		offset := uintptr(unsafe.Pointer(v.name)) - uintptr(start)
		if offset >= uintptr(len(buf)) {
			continue
		}
		chars := unsafe.Slice(v.name, min((uintptr(len(buf))-offset)/2, 512))
		name := syscall.UTF16ToString(chars)
		// A physical engine has one instance per process. Sum those instances
		// before choosing the busiest engine across adapters.
		_, engine, ok := strings.Cut(name, "_luid_")
		if ok {
			engines[engine] += v.value
		}
	}
	var best *float64
	for _, load := range engines {
		if best == nil || load > *best {
			best = percent(load)
		}
	}
	return best
}
