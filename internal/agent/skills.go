package agent

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Skill is an agent skill installed on this machine or in a project: a
// folder holding a SKILL.md with instructions an agent can load, such as
// "frontend-engineer".
type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// Path is the skill's SKILL.md file.
	Path string `json:"path"`
	// Scope is "project" for skills inside the project's folder, otherwise
	// "user".
	Scope string `json:"scope"`
	// Agents lists the agents (by ID) that pick the skill up on their own
	// from where it is installed.
	Agents []string `json:"agents,omitempty"`
}

// skillRoot is a folder holding skills, one per subfolder.
type skillRoot struct {
	dir    string
	scope  string
	agents []string
}

// homeDir is os.UserHomeDir, replaceable in tests.
var homeDir = os.UserHomeDir

// skillRoots lists the folders agents load skills from, project folders
// first so a project's own skill wins over a user one of the same name.
func skillRoots(projectDir string) []skillRoot {
	var roots []skillRoot
	if projectDir = strings.TrimSpace(projectDir); projectDir != "" {
		roots = append(roots,
			skillRoot{filepath.Join(projectDir, ".claude", "skills"), "project", []string{"claude"}},
			skillRoot{filepath.Join(projectDir, ".agents", "skills"), "project", []string{"codex"}},
			skillRoot{filepath.Join(projectDir, ".codex", "skills"), "project", []string{"codex"}},
		)
	}
	if home, err := homeDir(); err == nil && home != "" {
		claudeHome := filepath.Join(home, ".claude")
		if dir := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR")); dir != "" {
			claudeHome = dir
		}
		codexHome := filepath.Join(home, ".codex")
		if dir := strings.TrimSpace(os.Getenv("CODEX_HOME")); dir != "" {
			codexHome = dir
		}
		roots = append(roots,
			skillRoot{filepath.Join(claudeHome, "skills"), "user", []string{"claude"}},
			skillRoot{filepath.Join(home, ".agents", "skills"), "user", []string{"codex"}},
			skillRoot{filepath.Join(codexHome, "skills"), "user", []string{"codex"}},
		)
	}
	return roots
}

// Skills lists the agent skills available to agents working in projectDir
// (which may be empty for user skills only), sorted by name. A skill
// installed in several places is listed once, with every agent that sees it.
func Skills(projectDir string) []Skill {
	byName := map[string]int{}
	var out []Skill
	for _, root := range skillRoots(projectDir) {
		entries, err := os.ReadDir(root.dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			path := filepath.Join(root.dir, entry.Name(), "SKILL.md")
			info, err := os.Stat(path) // follows symlinked skill folders
			if err != nil || info.IsDir() {
				continue
			}
			name, description := readSkillHeader(path)
			if name == "" {
				name = entry.Name()
			}
			key := strings.ToLower(name)
			if i, ok := byName[key]; ok {
				out[i].Agents = mergeAgents(out[i].Agents, root.agents)
				if out[i].Description == "" {
					out[i].Description = description
				}
				continue
			}
			byName[key] = len(out)
			out = append(out, Skill{
				Name:        name,
				Description: description,
				Path:        path,
				Scope:       root.scope,
				Agents:      append([]string(nil), root.agents...),
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// FindSkill looks up an available skill by name, case-insensitively.
func FindSkill(skills []Skill, name string) (Skill, bool) {
	name = strings.TrimLeft(strings.TrimSpace(name), "/$")
	for _, s := range skills {
		if strings.EqualFold(s.Name, name) {
			return s, true
		}
	}
	return Skill{}, false
}

func mergeAgents(have, add []string) []string {
	for _, id := range add {
		found := false
		for _, h := range have {
			if h == id {
				found = true
				break
			}
		}
		if !found {
			have = append(have, id)
		}
	}
	return have
}

// readSkillHeader reads the name and description from a SKILL.md's YAML
// front matter. It understands the simple "key: value" form skills use,
// including quoted values and folded (">" or "|") descriptions.
func readSkillHeader(path string) (name, description string) {
	f, err := os.Open(path)
	if err != nil {
		return "", ""
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	if !scanner.Scan() || strings.TrimSpace(scanner.Text()) != "---" {
		return "", ""
	}
	var block *string // a folded value being collected
	var lines []string
	flush := func() {
		if block != nil {
			*block = strings.Join(lines, " ")
		}
		block, lines = nil, nil
	}
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "---" {
			break
		}
		if block != nil && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") || strings.TrimSpace(line) == "") {
			if t := strings.TrimSpace(line); t != "" {
				lines = append(lines, t)
			}
			continue
		}
		flush()
		key, value, ok := strings.Cut(line, ":")
		if !ok || strings.HasPrefix(line, " ") {
			continue
		}
		var target *string
		switch strings.TrimSpace(key) {
		case "name":
			target = &name
		case "description":
			target = &description
		default:
			continue
		}
		value = strings.TrimSpace(value)
		if value == "" || strings.HasPrefix(value, ">") || strings.HasPrefix(value, "|") {
			block = target
			continue
		}
		*target = unquoteYAML(value)
	}
	flush()
	return strings.TrimSpace(name), strings.TrimSpace(description)
}

func unquoteYAML(v string) string {
	if len(v) >= 2 {
		if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
			if v != "" && v[0] != '\'' {
				v = strings.ReplaceAll(v, `\"`, `"`)
			}
			v = strings.ReplaceAll(v, "''", "'")
		}
	}
	return v
}
