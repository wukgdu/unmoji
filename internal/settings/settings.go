// Package settings stores small user preferences in the system config
// directory.
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Renderer selects how MyGo draws the native UI.
type Renderer string

const (
	RendererCPU Renderer = "cpu"
	RendererGPU Renderer = "gpu"
)

// Settings is the persisted configuration.
type Settings struct {
	Renderer Renderer `json:"renderer"`
}

// Default returns the safe defaults: CPU rendering.
func Default() Settings {
	return Settings{Renderer: RendererCPU}
}

// Load reads the settings file. A missing or invalid file yields the
// defaults.
func Load() Settings {
	s := Default()
	p, err := Path()
	if err != nil {
		return s
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return s
	}
	var loaded Settings
	if err := json.Unmarshal(b, &loaded); err != nil {
		return s
	}
	if loaded.Renderer == RendererGPU {
		s.Renderer = RendererGPU
	}
	return s
}

// Save writes the settings atomically enough for a small preferences file.
func Save(s Settings) error {
	if s.Renderer != RendererGPU {
		s.Renderer = RendererCPU
	}
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		// Windows cannot rename over an existing file.
		_ = os.Remove(p)
		return os.Rename(tmp, p)
	}
	return nil
}

// Apply sets MyGo's renderer environment variable. It must run before the
// first window is created.
func (s Settings) Apply() {
	if s.Renderer == RendererGPU {
		_ = os.Setenv("MYGO_GPU", "1")
		return
	}
	_ = os.Setenv("MYGO_GPU", "0")
}

// Path returns the settings file path.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "unmoji", "settings.json"), nil
}
