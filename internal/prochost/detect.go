package prochost

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// DetectedStart describes one candidate startup preset discovered from a project directory.
type DetectedStart struct {
	Name    string   `json:"name"`
	Label   string   `json:"label"`
	Argv    []string `json:"argv"`
	Mode    string   `json:"mode"` // "service" | "console"
	Port    int      `json:"port,omitempty"`
	Health  string   `json:"health,omitempty"`
	StopCmd string   `json:"stop_cmd,omitempty"`
	Source  string   `json:"source"`
}

var makefileTargetRe = regexp.MustCompile(`^([a-zA-Z0-9_-]+)\s*:`)

// Detect inspects cwd for common project manifests (package.json, go.mod, pyproject.toml,
// Makefile, Minecraft server jars) and returns candidate startup specs.
func Detect(cwd string) ([]DetectedStart, error) {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return nil, ErrBadSpec
	}
	st, err := os.Stat(cwd)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		cwd = filepath.Dir(cwd)
	}
	base := filepath.Base(cwd)
	var out []DetectedStart

	// 1. Node / package.json
	if raw, err := os.ReadFile(filepath.Join(cwd, "package.json")); err == nil {
		var pkg struct {
			Name    string            `json:"name"`
			Scripts map[string]string `json:"scripts"`
		}
		if json.Unmarshal(raw, &pkg) == nil && len(pkg.Scripts) > 0 {
			pm := "npm"
			if _, err := os.Stat(filepath.Join(cwd, "pnpm-lock.yaml")); err == nil {
				pm = "pnpm"
			} else if _, err := os.Stat(filepath.Join(cwd, "bun.lockb")); err == nil {
				pm = "bun"
			} else if _, err := os.Stat(filepath.Join(cwd, "bun.lock")); err == nil {
				pm = "bun"
			} else if _, err := os.Stat(filepath.Join(cwd, "yarn.lock")); err == nil {
				pm = "yarn"
			}
			for _, script := range []string{"dev", "start", "serve", "preview"} {
				cmdText, ok := pkg.Scripts[script]
				if !ok {
					continue
				}
				port := inferPortFromScript(cmdText)
				health := ""
				if port > 0 {
					health = "port"
				}
				argv := []string{pm, "run", script}
				if pm == "yarn" {
					argv = []string{"yarn", script}
				}
				out = append(out, DetectedStart{
					Name:   cmpStr(pkg.Name, base),
					Label:  pm + " " + script,
					Argv:   argv,
					Mode:   "service",
					Port:   port,
					Health: health,
					Source: "package.json",
				})
			}
		}
	}

	// 2. Go / go.mod
	if _, err := os.Stat(filepath.Join(cwd, "go.mod")); err == nil {
		target := "."
		if entries, err := os.ReadDir(filepath.Join(cwd, "cmd")); err == nil {
			for _, e := range entries {
				if e.IsDir() {
					target = "./cmd/" + e.Name()
					break
				}
			}
		}
		out = append(out, DetectedStart{
			Name:   base,
			Label:  "go run " + target,
			Argv:   []string{"go", "run", target},
			Mode:   "service",
			Source: "go.mod",
		})
	}

	// 3. Python / pyproject.toml or requirements.txt
	if _, err := os.Stat(filepath.Join(cwd, "pyproject.toml")); err == nil {
		if _, err := os.Stat(filepath.Join(cwd, "main.py")); err == nil {
			out = append(out, DetectedStart{
				Name:   base,
				Label:  "python3 main.py",
				Argv:   []string{"python3", "main.py"},
				Mode:   "service",
				Source: "pyproject.toml",
			})
		} else if _, err := os.Stat(filepath.Join(cwd, "app.py")); err == nil {
			out = append(out, DetectedStart{
				Name:   base,
				Label:  "python3 app.py",
				Argv:   []string{"python3", "app.py"},
				Mode:   "service",
				Source: "pyproject.toml",
			})
		}
	} else if _, err := os.Stat(filepath.Join(cwd, "main.py")); err == nil {
		out = append(out, DetectedStart{
			Name:   base,
			Label:  "python3 main.py",
			Argv:   []string{"python3", "main.py"},
			Mode:   "service",
			Source: "main.py",
		})
	}

	// 4. Minecraft / Java server jars (interactive console preset)
	if entries, err := os.ReadDir(cwd); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			low := strings.ToLower(e.Name())
			if strings.HasSuffix(low, ".jar") && (strings.Contains(low, "server") || strings.Contains(low, "paper") || strings.Contains(low, "purpur") || strings.Contains(low, "fabric") || strings.Contains(low, "spigot")) {
				out = append(out, DetectedStart{
					Name:    base,
					Label:   "java " + e.Name(),
					Argv:    []string{"java", "-Xms1G", "-Xmx2G", "-jar", e.Name(), "nogui"},
					Mode:    "console",
					Port:    25565,
					Health:  "port",
					StopCmd: "stop",
					Source:  e.Name(),
				})
				break
			}
		}
	}

	// 5. Makefile (run / dev / start targets)
	if raw, err := os.ReadFile(filepath.Join(cwd, "Makefile")); err == nil {
		lines := strings.Split(string(raw), "\n")
		want := []string{"dev", "run", "start", "serve"}
		for _, line := range lines {
			m := makefileTargetRe.FindStringSubmatch(line)
			if len(m) == 2 && slices.Contains(want, m[1]) {
				out = append(out, DetectedStart{
					Name:   base,
					Label:  "make " + m[1],
					Argv:   []string{"make", m[1]},
					Mode:   "service",
					Source: "Makefile",
				})
			}
		}
	}

	return out, nil
}

func cmpStr(a, b string) string {
	a = strings.TrimSpace(a)
	if a != "" {
		return a
	}
	return b
}

func inferPortFromScript(s string) int {
	low := strings.ToLower(s)
	switch {
	case strings.Contains(low, "vite"):
		return 5173
	case strings.Contains(low, "next"):
		return 3000
	case strings.Contains(low, "uvicorn") || strings.Contains(low, "fastapi"):
		return 8000
	case strings.Contains(low, "flask"):
		return 5000
	default:
		return 0
	}
}
