package agent

import (
	"embed"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed builtin
var builtinFS embed.FS

// Skill is a reusable workflow: a folder with a SKILL.md. Only the name and
// description sit in the system prompt; the body is loaded when the model
// calls use_skill, so many skills cost almost no context.
type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Source      string `json:"source"` // builtin, user or workspace
	Body        string `json:"-"`
	Dir         string `json:"-"`
}

// LoadSkills reads skills from the built-in set, ~/.phantom/skills and
// <workspace>/.phantom/skills. Later sources override earlier ones by name.
func LoadSkills(workspace string) []Skill {
	byName := map[string]Skill{}
	add := func(fsys fs.FS, root, source, realDir string) {
		join := func(parts ...string) string {
			if root == "." {
				return path.Join(parts...)
			}
			return path.Join(append([]string{root}, parts...)...)
		}
		entries, err := fs.ReadDir(fsys, root)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			b, err := fs.ReadFile(fsys, join(e.Name(), "SKILL.md"))
			if err != nil {
				continue
			}
			sk := ParseSkill(string(b))
			if sk.Name == "" {
				sk.Name = e.Name()
			}
			sk.Source = source
			if realDir != "" {
				sk.Dir = filepath.Join(realDir, e.Name())
			}
			byName[sk.Name] = sk
		}
	}
	add(builtinFS, "builtin", "builtin", "")
	add(os.DirFS(SkillsDir()), ".", "user", SkillsDir())
	if workspace != "" {
		d := filepath.Join(workspace, ".phantom", "skills")
		add(os.DirFS(d), ".", "workspace", d)
	}
	out := make([]Skill, 0, len(byName))
	for _, s := range byName {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// SkillsDir is where the user's own skills live.
func SkillsDir() string {
	if d := os.Getenv("PHANTOM_SKILLS"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".phantom", "skills")
}

// ParseSkill reads SKILL.md: optional "---" front matter with name and
// description, then the instructions.
func ParseSkill(text string) Skill {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var s Skill
	rest := text
	if after, ok := strings.CutPrefix(text, "---\n"); ok {
		if head, body, ok := strings.Cut(after, "\n---"); ok {
			for _, line := range strings.Split(head, "\n") {
				k, v, ok := strings.Cut(line, ":")
				if !ok {
					continue
				}
				v = strings.Trim(strings.TrimSpace(v), `"'`)
				switch strings.TrimSpace(k) {
				case "name":
					s.Name = v
				case "description":
					s.Description = v
				}
			}
			rest = strings.TrimPrefix(body, "\n")
		}
	}
	s.Body = strings.TrimSpace(rest)
	return s
}

// LoadInstructions gathers the user's standing instructions: the global
// ~/.phantom/instructions.md and the workspace's PHANTOM.md.
func LoadInstructions(workspace string) string {
	var parts []string
	home, _ := os.UserHomeDir()
	for _, p := range []string{filepath.Join(home, ".phantom", "instructions.md"), filepath.Join(workspace, "PHANTOM.md")} {
		if workspace == "" && strings.HasSuffix(p, "PHANTOM.md") {
			continue
		}
		if b, err := os.ReadFile(p); err == nil && strings.TrimSpace(string(b)) != "" {
			parts = append(parts, strings.TrimSpace(string(b)))
		}
	}
	return strings.Join(parts, "\n\n")
}
