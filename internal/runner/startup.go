package runner

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// ggml probes the executable directory for drivers even with --device none.
// Packages keep Vulkan out of that directory so a CPU retry never has to
// initialize the driver that may have just crashed.
func configureBackend(cmd *exec.Cmd, cpu bool) {
	name := "libggml-vulkan.so"
	if isWindows {
		name = "ggml-vulkan.dll"
	}
	dir := filepath.Dir(cmd.Path)
	plugin := filepath.Join(dir, "vulkan", name)
	if fi, err := os.Stat(plugin); err == nil && fi.Mode().IsRegular() && filepath.IsAbs(plugin) {
		cmd.Dir = dir // ggml also searches the working directory
		if !cpu {
			cmd.Env = append(cmd.Environ(), "GGML_BACKEND_PATH="+plugin)
		}
	}
	if cpu {
		env := cmd.Environ()
		cmd.Env = env[:0]
		for _, entry := range env {
			key, _, _ := strings.Cut(entry, "=")
			if !strings.EqualFold(key, "GGML_BACKEND_PATH") {
				cmd.Env = append(cmd.Env, entry)
			}
		}
	}
}

// Keep only the last part of startup, then stop recording before any
// prompts are sent. The process may still be writing when /health succeeds.
type startupLog struct {
	mu   sync.Mutex
	tail []byte
	done bool
}

const logLimit = 64 * 1024

func (s *startupLog) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(p)
	if !s.done {
		if n >= logLimit {
			s.tail = append(s.tail[:0], p[n-logLimit:]...)
		} else {
			if extra := len(s.tail) + n - logLimit; extra > 0 {
				s.tail = s.tail[:copy(s.tail, s.tail[extra:])]
			}
			s.tail = append(s.tail, p...)
		}
	}
	return n, nil
}

func (s *startupLog) finish() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := string(s.tail)
	s.done, s.tail = true, nil
	return out
}

type loadFailure struct {
	reason string
	retry  bool
}

func (f *loadFailure) Error() string { return f.reason }

// Only return known diagnoses and exit codes to API clients. Raw runtime
// output can contain local paths, model metadata and environment details.
func diagnose(log string, code int) *loadFailure {
	log = strings.ToLower(log)
	has := func(keys ...string) bool {
		for _, k := range keys {
			if strings.Contains(log, k) {
				return true
			}
		}
		return false
	}
	switch {
	case has("unknown model architecture", "unsupported model architecture", "unsupported architecture", "unknown tensor type", "unsupported gguf version"):
		return &loadFailure{"This engine does not support the model architecture or GGUF version. Choose a compatible GGUF in Models.", false}
	case has("missing split", "failed to load split", "failed to open split", "invalid split", "split file", "first split"):
		return &loadFailure{"This model needs multiple GGUF files. Import a single-file version in Models.", false}
	case has("vk_error", "vulkan error", "device lost", "out of device memory"):
		return &loadFailure{"The graphics driver could not load the model.", true}
	case has("out of memory", "cannot allocate memory", "failed to allocate", "allocation failed", "std::bad_alloc", "paging file is too small") || uint32(code) == 0xc0000017 || uint32(code) == 0xc000012d:
		return &loadFailure{"The engine ran out of memory. Close other apps or select a smaller model in Models.", true}
	case has("invalid magic", "invalid gguf", "file is too small", "file too small", "unexpected end of file", "failed to read", "data is not within the file bounds", "wrong number of tensors", "missing tensor", "model is corrupted or incomplete"):
		return &loadFailure{"The engine could not read the model weights. Check that the GGUF is complete and compatible, then import it again.", false}
	case has("failed to open", "permission denied", "no such file or directory"):
		return &loadFailure{"The engine could not open a required file. Check that the model files are present and readable.", false}
	case has("error in argument", "invalid argument:", "unknown argument:"):
		return &loadFailure{"The engine rejected a startup option. Check the configured llama-server version.", false}
	case uint32(code) == 0xc0000135:
		return &loadFailure{"A runtime library is missing. Repair Phantom or extract the entire portable package.", false}
	case uint32(code) == 0xc000001d:
		return &loadFailure{"The engine tried to use a CPU instruction that this device does not support.", false}
	default:
		status := fmt.Sprintf("exit code %d", code)
		if code == -1 && !isWindows {
			status = "terminated by a signal"
		} else if uint32(code) >= 0x80000000 {
			status = fmt.Sprintf("exit code 0x%08X", uint32(code))
		}
		return &loadFailure{"The engine stopped during startup (" + status + ").", true}
	}
}

var (
	modelBuffer = regexp.MustCompile(`load_tensors:\s+(\S+)\s+model buffer size\s*=\s*([0-9.]+) MiB`)
	threadCount = regexp.MustCompile(`llama threadpool init, n_threads = ([0-9]+)`)
)

// b13171 can report offloaded layers even with no GPU. Only count actual
// device model allocations, excluding host staging, KV and compute buffers.
// Never expose raw log lines or paths to the browser.
func executionSummary(log string, forced bool) string {
	var deviceMiB float64
	host, unknown := false, false
	for _, m := range modelBuffer.FindAllStringSubmatch(log, -1) {
		n, err := strconv.ParseFloat(m[2], 64)
		if err != nil || n <= 0 {
			continue
		}
		switch {
		case strings.HasPrefix(m[1], "CPU"), strings.HasSuffix(m[1], "_Host"):
			host = true
		case strings.HasPrefix(m[1], "Vulkan"), strings.HasPrefix(m[1], "CUDA"), strings.HasPrefix(m[1], "ROCm"), strings.HasPrefix(m[1], "Metal"):
			deviceMiB += n
		default:
			unknown = true
		}
	}
	var mode string
	switch {
	case forced:
		mode = "CPU only"
	case len(log) >= logLimit:
		return ""
	case deviceMiB > 0:
		mode = fmt.Sprintf("GPU · %.0f MiB", deviceMiB)
	case host && !unknown:
		mode = "CPU"
	default:
		return ""
	}
	if m := threadCount.FindStringSubmatch(log); m != nil {
		if m[1] == "1" {
			mode += " · 1 thread"
		} else {
			mode += " · " + m[1] + " threads"
		}
	}
	return mode
}
