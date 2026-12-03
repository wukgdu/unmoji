package main

import (
	_ "embed"
	"log"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"unmoji/internal/app"
	"unmoji/internal/archive"
)

//go:embed resources/icon.png
var iconPNG []byte

func main() {
	a := app.New()
	a.SetIconPNG(iconPNG)

	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		if w := a.Window(); w != nil {
			w.Restore()
			w.Focus()
		}
		for _, arg := range args {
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
			for _, path := range e.Paths {
				a.Open(path)
				return
			}
		})
		if len(os.Args) > 1 {
			a.Open(os.Args[1])
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
