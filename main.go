package main

import (
	_ "embed"
	"encoding/json"
	"log"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"unmoji/internal/app"
	"unmoji/internal/archive"
	"unmoji/internal/settings"
)

//go:embed resources/icon.png
var iconPNG []byte

//go:embed mygo.json
var mygoConfig []byte

func main() {
	var cfg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(mygoConfig, &cfg); err == nil && cfg.Version != "" {
		mygo.App.SetVersion(cfg.Version)
	}

	s := settings.Load()
	// An explicit MYGO_GPU wins, so CPU can be forced for troubleshooting.
	switch os.Getenv("MYGO_GPU") {
	case "0":
		s.Renderer = settings.RendererCPU
	case "1":
		s.Renderer = settings.RendererGPU
	}
	s.Apply()

	a := app.New()
	a.SetIconPNG(iconPNG)
	a.SetRenderer(s.Renderer)

	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		if w := a.Window(); w != nil {
			w.Restore()
			w.Focus()
		}
		for _, arg := range args {
			if info, err := os.Stat(arg); err == nil && info.IsDir() {
				a.Open(arg)
				return
			}
			if archive.IsArchiveExt(arg) {
				a.Open(arg)
				return
			}
		}
	})
	mygo.App.OnOpenFile(func(path string) {
		a.Open(path)
	})

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     "解乱 Unmoji",
			Width:     1120,
			Height:    780,
			MinWidth:  920,
			MinHeight: 620,
			StateKey:  "main",
			Content:   ui.View(a.View),
		})
		a.SetWindow(win)
		win.OnFileDrop(func(e *mygo.FileDropEvent) {
			a.OpenDropped(e.Paths)
		})
		if len(os.Args) > 1 {
			a.Open(os.Args[1])
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
