package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaults(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if got := Load(); got.Renderer != RendererCPU {
		t.Errorf("default renderer = %q, want cpu", got.Renderer)
	}
}

func TestSaveLoad(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := Save(Settings{Renderer: RendererGPU}); err != nil {
		t.Fatal(err)
	}
	if got := Load(); got.Renderer != RendererGPU {
		t.Errorf("renderer = %q, want gpu", got.Renderer)
	}
	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidFallsBackToCPU(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Load(); got.Renderer != RendererCPU {
		t.Errorf("renderer = %q, want cpu", got.Renderer)
	}
}

func TestApply(t *testing.T) {
	t.Setenv("MYGO_GPU", "")
	Default().Apply()
	if got := os.Getenv("MYGO_GPU"); got != "0" {
		t.Errorf("cpu MYGO_GPU = %q, want 0", got)
	}
	Settings{Renderer: RendererGPU}.Apply()
	if got := os.Getenv("MYGO_GPU"); got != "1" {
		t.Errorf("gpu MYGO_GPU = %q, want 1", got)
	}
}
