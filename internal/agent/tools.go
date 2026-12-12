package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Tool is one capability the model can call.
type Tool struct {
	Name        string
	Description string
	// Props are JSON-schema properties; Required lists the mandatory ones.
	Props    map[string]any
	Required []string
	// Mutating tools change files or run programs and need approval unless
	// the run is in auto mode.
	Mutating bool
	Run      func(ctx context.Context, args map[string]any) (string, error)
}

func prop(typ, desc string) map[string]any { return map[string]any{"type": typ, "description": desc} }

func (t Tool) spec() map[string]any {
	req := t.Required
	if req == nil {
		req = []string{}
	}
	return map[string]any{"type": "function", "function": map[string]any{
		"name": t.Name, "description": t.Description,
		"parameters": map[string]any{"type": "object", "properties": t.Props, "required": req},
	}}
}

func strArg(a map[string]any, k string) string {
	s, _ := a[k].(string)
	return s
}

func intArg(a map[string]any, k string, def int) int {
	switch v := a[k].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return def
}

const (
	maxReadBytes   = 256 << 10
	maxOutputBytes = 16 << 10
)

var skipDirs = map[string]bool{".git": true, "node_modules": true, ".venv": true, "__pycache__": true, "target": true, "dist": true}

func fileTools(w *Workspace, allowShell bool) []Tool {
	tools := []Tool{
		{
			Name: "list_dir", Description: "List files and folders in a workspace folder. Folders end with /.",
			Props:    map[string]any{"path": prop("string", "Folder, relative to the workspace (default: the workspace root)"), "recursive": prop("boolean", "Also list sub-folders, up to 3 levels deep")},
			Required: nil,
			Run: func(_ context.Context, a map[string]any) (string, error) {
				dir, err := w.Resolve(strArg(a, "path"))
				if err != nil {
					return "", err
				}
				depth := 1
				if r, _ := a["recursive"].(bool); r {
					depth = 3
				}
				var out []string
				base := strings.Count(dir, string(os.PathSeparator))
				err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
					if err != nil || p == dir {
						return nil
					}
					if d.IsDir() && skipDirs[d.Name()] {
						return filepath.SkipDir
					}
					if strings.Count(p, string(os.PathSeparator))-base > depth {
						if d.IsDir() {
							return filepath.SkipDir
						}
						return nil
					}
					name := w.Rel(p)
					if d.IsDir() {
						name += "/"
					}
					out = append(out, name)
					if len(out) >= 300 {
						return errors.New("limit")
					}
					return nil
				})
				if len(out) == 0 {
					return "(empty)", nil
				}
				s := strings.Join(out, "\n")
				if err != nil {
					s += "\n... (list truncated at 300 entries)"
				}
				return s, nil
			},
		},
		{
			Name: "read_file", Description: "Read a text file. Returns numbered lines. Use offset and limit for large files.",
			Props:    map[string]any{"path": prop("string", "File path, relative to the workspace"), "offset": prop("integer", "First line to read, starting at 1"), "limit": prop("integer", "Maximum number of lines (default 400)")},
			Required: []string{"path"},
			Run: func(_ context.Context, a map[string]any) (string, error) {
				p, err := w.Resolve(strArg(a, "path"))
				if err != nil {
					return "", err
				}
				b, err := readCapped(p)
				if err != nil {
					return "", err
				}
				lines := strings.Split(string(b), "\n")
				off, lim := intArg(a, "offset", 1), intArg(a, "limit", 400)
				if off < 1 {
					off = 1
				}
				if lim < 1 {
					lim = 400
				}
				if off > len(lines) {
					return "", fmt.Errorf("file has only %d lines", len(lines))
				}
				end := off - 1 + lim
				if end > len(lines) {
					end = len(lines)
				}
				var sb strings.Builder
				for i := off - 1; i < end; i++ {
					fmt.Fprintf(&sb, "%d\t%s\n", i+1, lines[i])
				}
				if end < len(lines) {
					fmt.Fprintf(&sb, "... (%d more lines; call read_file with offset=%d)\n", len(lines)-end, end+1)
				}
				return sb.String(), nil
			},
		},
		{
			Name: "search_files", Description: "Search file contents with a regular expression. Returns path:line: text.",
			Props:    map[string]any{"pattern": prop("string", "Regular expression"), "path": prop("string", "Folder to search (default: workspace root)")},
			Required: []string{"pattern"},
			Run: func(_ context.Context, a map[string]any) (string, error) {
				re, err := regexp.Compile(strArg(a, "pattern"))
				if err != nil {
					return "", fmt.Errorf("bad pattern: %w", err)
				}
				root, err := w.Resolve(strArg(a, "path"))
				if err != nil {
					return "", err
				}
				var hits []string
				_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
					if err != nil {
						return nil
					}
					if d.IsDir() {
						if skipDirs[d.Name()] {
							return filepath.SkipDir
						}
						return nil
					}
					b, err := readCapped(p)
					if err != nil {
						return nil
					}
					for i, line := range strings.Split(string(b), "\n") {
						if re.MatchString(line) {
							if len(line) > 200 {
								line = line[:200] + "..."
							}
							hits = append(hits, fmt.Sprintf("%s:%d: %s", w.Rel(p), i+1, line))
							if len(hits) >= 100 {
								return errors.New("limit")
							}
						}
					}
					return nil
				})
				if len(hits) == 0 {
					return "no matches", nil
				}
				return strings.Join(hits, "\n"), nil
			},
		},
		{
			Name: "write_file", Description: "Create a file or completely replace its contents. Prefer edit_file for small changes to existing files.",
			Props:    map[string]any{"path": prop("string", "File path, relative to the workspace"), "content": prop("string", "Full new file contents")},
			Required: []string{"path", "content"}, Mutating: true,
			Run: func(_ context.Context, a map[string]any) (string, error) {
				p, err := w.Resolve(strArg(a, "path"))
				if err != nil {
					return "", err
				}
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					return "", err
				}
				content := strArg(a, "content")
				if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
					return "", err
				}
				return fmt.Sprintf("wrote %d bytes to %s", len(content), w.Rel(p)), nil
			},
		},
		{
			Name: "edit_file", Description: "Replace exact text in an existing file. old_text must match exactly once (include enough surrounding lines), unless replace_all is true.",
			Props: map[string]any{"path": prop("string", "File path, relative to the workspace"), "old_text": prop("string", "Exact text to find"),
				"new_text": prop("string", "Replacement text"), "replace_all": prop("boolean", "Replace every occurrence")},
			Required: []string{"path", "old_text", "new_text"}, Mutating: true,
			Run: func(_ context.Context, a map[string]any) (string, error) {
				p, err := w.Resolve(strArg(a, "path"))
				if err != nil {
					return "", err
				}
				b, err := readCapped(p)
				if err != nil {
					return "", err
				}
				oldT, newT := strArg(a, "old_text"), strArg(a, "new_text")
				if oldT == "" {
					return "", errors.New("old_text is empty")
				}
				n := strings.Count(string(b), oldT)
				all, _ := a["replace_all"].(bool)
				switch {
				case n == 0:
					return "", errors.New("old_text was not found; read the file again and copy the text exactly")
				case n > 1 && !all:
					return "", fmt.Errorf("old_text matches %d places; add more context or set replace_all", n)
				}
				out := strings.Replace(string(b), oldT, newT, -1)
				if err := os.WriteFile(p, []byte(out), 0o644); err != nil {
					return "", err
				}
				return fmt.Sprintf("edited %s (%d replacement(s))", w.Rel(p), n), nil
			},
		},
	}
	if allowShell {
		tools = append(tools, Tool{
			Name: "run_command", Description: "Run a shell command in the workspace folder (60 second limit). Returns combined output.",
			Props:    map[string]any{"command": prop("string", "The command line to run")},
			Required: []string{"command"}, Mutating: true,
			Run: func(ctx context.Context, a map[string]any) (string, error) {
				ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
				defer cancel()
				var cmd *exec.Cmd
				if runtime.GOOS == "windows" {
					cmd = exec.CommandContext(ctx, "cmd", "/C", strArg(a, "command"))
				} else {
					cmd = exec.CommandContext(ctx, "sh", "-c", strArg(a, "command"))
				}
				cmd.Dir = w.Root
				var buf bytes.Buffer
				cmd.Stdout, cmd.Stderr = &buf, &buf
				err := cmd.Run()
				out := buf.String()
				if len(out) > maxOutputBytes {
					out = out[:maxOutputBytes] + "\n... (output truncated)"
				}
				if ctx.Err() != nil {
					return out + "\n(timed out after 60s)", nil
				}
				if err != nil {
					return out + "\n(" + err.Error() + ")", nil
				}
				return out, nil
			},
		})
	}
	return tools
}

// readCapped reads a text file, refusing binaries and very large files.
func readCapped(p string) ([]byte, error) {
	fi, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if fi.IsDir() {
		return nil, errors.New("that is a folder; use list_dir")
	}
	if fi.Size() > maxReadBytes {
		return nil, fmt.Errorf("file is %d KB, over the %d KB limit; use search_files or read a part", fi.Size()>>10, maxReadBytes>>10)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	head := b
	if len(head) > 8000 {
		head = head[:8000]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return nil, errors.New("binary file")
	}
	return b, nil
}
