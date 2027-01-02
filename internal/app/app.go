// Package app holds Unmoji's state and turns it into the native Lobe UI.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"unmoji/internal/archive"
	"unmoji/internal/encoding"
	"unmoji/internal/extract"
	"unmoji/internal/folder"
	"unmoji/internal/settings"
)

// appMode picks what the window repairs.
type appMode string

const (
	modeArchive appMode = "archive"
	modeFolder  appMode = "folder"
)

// previewRowHeight keeps the flat table and the tree at the same row height.
const previewRowHeight float32 = 38

// App is the single window's state. The view reads it on the main thread;
// background work publishes changes with Window.Update.
type archiveState struct {
	openSeq       int
	formatSeq     int
	pendingOpen   string
	loading       bool
	formatLoading bool
	loadErr       string

	archivePath  string
	format       archive.Format
	formatChoice string
	ar           archive.Archive
	entries      []archive.Entry
	detection    encoding.Result

	sourceChoice string
	sourceEnc    encoding.ID
	destEnc      string

	rows     []extract.Row
	stats    extract.Stats
	checked  []bool
	selDirty bool
	table    ui.ListState
	query    string
	filter   int // 0 all, 1 changed, 2 warnings, 3 selected, 4 unselected, 5 skipped
	viewRows []int

	showExtract   bool
	showPassword  bool
	password      string
	pendingPath   string
	pendingFormat archive.Format

	archiveSize   int64
	destPath      string
	destChecked   string
	destExists    map[int]bool
	destConflicts int
	destFree      uint64
	destFreeErr   error

	conflict         string
	showConflict     bool
	conflictPath     string
	conflictCh       chan extract.Decision
	conflictApplyAll bool
	applyAll         bool
	applyAllPolicy   string
	safetyWarning    string
	confirmRisks     bool

	preserveTimes bool
	preservePerms bool
	skipJunk      bool

	entryEnc      map[int]encoding.ID
	entrySelect   map[int]*string
	treeMode      bool
	treeList      ui.ListState
	treeCollapsed map[string]bool
	treeView      []treeRow

	extracting   bool
	showProgress bool
	progress     extract.Progress
	ctx          context.Context
	cancel       context.CancelFunc

	report     *extract.Report
	showReport bool
}

type folderState struct {
	folderSeq             int
	folderBuildSeq        int
	folderBuildRunning    bool
	folderBuildDirty      bool
	folderPlanning        bool
	folderPlanner         *folder.Planner
	folderRoot            string
	folderRecursive       bool
	folderLoading         bool
	folderErr             string
	folderEntries         []folder.Entry
	folderRows            []folder.Row
	folderStats           folder.Stats
	folderChecked         []bool
	folderSelDirty        bool
	folderDetection       encoding.Result
	folderSourceChoice    string
	folderSourceEnc       encoding.ID
	folderEntryEnc        map[int]encoding.ID
	folderEntrySelect     map[int]*string
	folderConflict        string
	folderQuery           string
	folderFilter          int
	folderTreeMode        bool
	folderViewRows        []int
	folderList            ui.ListState
	folderTreeList        ui.ListState
	folderTreeCollapsed   map[string]bool
	folderTreeView        []treeRow
	folderApplying        bool
	folderUndo            []folder.Rename
	folderUndoRoot        string
	showFolderConfirm     bool
	showFolderReport      bool
	showFolderUnsupported bool
	folderReport          folder.Report
	folderReportUndo      bool
}

type App struct {
	win     *mygo.Window
	iconPNG []byte
	icon    ui.ImageSource

	mode appMode

	archiveState
	folderState

	showCandidates bool
	candidateDet   *encoding.Result
	candidateApply func(encoding.ID)

	renderer      settings.Renderer
	showSettings  bool
	settingsDraft string
	settingsErr   string
	showRestart   bool
	showAbout     bool
}

// New makes an empty app.
func New() *App {
	return &App{
		archiveState: archiveState{
			sourceChoice:  string(encoding.Auto),
			sourceEnc:     encoding.UTF8,
			destEnc:       string(encoding.UTF8),
			preserveTimes: true,
			preservePerms: true,
			skipJunk:      true,
			conflict:      "rename",
			destExists:    map[int]bool{},
			entryEnc:      map[int]encoding.ID{},
			entrySelect:   map[int]*string{},
			treeCollapsed: map[string]bool{},
			table:         ui.ListState{RowHeight: previewRowHeight},
		},
		folderState: folderState{
			folderRecursive:     true,
			folderFilter:        1,
			folderSourceChoice:  string(encoding.Auto),
			folderSourceEnc:     encoding.UTF8,
			folderEntryEnc:      map[int]encoding.ID{},
			folderEntrySelect:   map[int]*string{},
			folderConflict:      "rename",
			folderTreeCollapsed: map[string]bool{},
			folderList:          ui.ListState{RowHeight: previewRowHeight},
			folderPlanner:       folder.NewPlanner(),
		},
		mode:     modeArchive,
		renderer: settings.RendererCPU,
	}
}

// SetWindow gives the app the window it draws into.
// SetIconPNG provides the application icon for the window, the taskbar and
// the app menu. It decodes the PNG once and keeps the bytes for the window.
func (a *App) SetIconPNG(png []byte) {
	a.iconPNG = append([]byte(nil), png...)
	src, err := ui.DecodeImage(a.iconPNG)
	if err != nil {
		return
	}
	a.icon = src
	if a.win != nil {
		_ = a.win.SetIcon(a.iconPNG)
	}
}

func (a *App) SetWindow(w *mygo.Window) {
	a.win = w
	if len(a.iconPNG) > 0 {
		_ = w.SetIcon(a.iconPNG)
		// Re-apply once the native window exists, for platforms that create
		// it lazily.
		w.OnReadyToShow(func() { _ = w.SetIcon(a.iconPNG) })
	}
	if a.pendingOpen != "" {
		path := a.pendingOpen
		a.pendingOpen = ""
		a.Open(path)
	}
}

// Window returns the app's window, or nil before it is created.
func (a *App) Window() *mygo.Window { return a.win }

// SetRenderer records the renderer chosen at startup.
func (a *App) SetRenderer(r settings.Renderer) { a.renderer = r }

// OpenAbout shows the about dialog.
func (a *App) OpenAbout() { a.showAbout = true }

// OpenSettings shows the preferences dialog.
func (a *App) OpenSettings() {
	a.settingsDraft = string(a.renderer)
	a.settingsErr = ""
	a.showSettings = true
}

func (a *App) saveSettings() {
	r := settings.Renderer(a.settingsDraft)
	if r != settings.RendererGPU {
		r = settings.RendererCPU
	}
	if err := settings.Save(settings.Settings{Renderer: r}); err != nil {
		a.settingsErr = err.Error()
		a.showSettings = true
		return
	}
	changed := r != a.renderer
	a.renderer = r
	a.applyRendererEnv()
	a.settingsErr = ""
	a.showSettings = false
	if changed {
		a.showRestart = true
	}
}

// applyRendererEnv makes the current process environment match the chosen
// renderer, so a Relaunch passes it to the child instead of the CPU value
// the app set for its own startup.
func (a *App) applyRendererEnv() {
	settings.Settings{Renderer: a.renderer}.Apply()
}

// Restart relaunches the app so a renderer change takes effect.
func (a *App) Restart() {
	a.applyRendererEnv()
	a.showRestart = false
	mygo.App.Relaunch()
}

// update runs f on the UI thread. Tests run without a window, where f runs
// directly.
func (a *App) update(f func()) {
	if a.win == nil {
		f()
		return
	}
	a.win.Update(f)
}

// Open starts reading path in the background with no password.
func (a *App) Open(path string) { a.open(path, "") }

func (a *App) open(path, password string) {
	if a.win == nil {
		a.pendingOpen = path
		return
	}
	if a.extracting {
		return
	}
	a.formatSeq++
	a.formatLoading = false
	info, err := os.Stat(path)
	if err != nil {
		a.loadErr = err.Error()
		return
	}
	if info.IsDir() {
		if runtime.GOOS != "linux" {
			a.showFolderUnsupported = true
			return
		}
		a.loadErr = "这是一个文件夹，请选择压缩包文件。"
		return
	}

	a.openSeq++
	seq := a.openSeq
	a.loading = true
	a.loadErr = ""

	go func() {
		format := archive.Detect(path)
		ar, err := archive.Open(path, format, archive.OpenOptions{Password: password})
		if err != nil {
			a.update(func() {
				if seq != a.openSeq {
					return
				}
				a.loading = false
				switch {
				case errors.Is(err, archive.ErrPasswordRequired):
					a.pendingPath = path
					a.pendingFormat = format
					a.password = password
					a.showPassword = true
					a.loadErr = ""
				case errors.Is(err, archive.ErrBadPassword):
					a.loadErr = "密码不正确，请重试。"
					a.showPassword = true
					a.pendingPath = path
					a.pendingFormat = format
				default:
					a.loadErr = friendlyOpenError(err, format)
				}
			})
			return
		}
		entries := ar.Entries()
		det := detectEntries(entries)
		a.update(func() {
			if seq != a.openSeq {
				_ = ar.Close()
				return
			}
			if a.ar != nil {
				_ = a.ar.Close()
			}
			a.ar = ar
			a.archivePath = path
			a.archiveSize = info.Size()
			a.password = password
			a.entries = entries
			a.format = format
			a.formatChoice = string(format)
			a.detection = det
			a.sourceChoice = string(encoding.Auto)
			a.sourceEnc = det.Best
			if det.ASCIIOnly {
				a.sourceEnc = encoding.UTF8
			}
			a.destEnc = string(encoding.UTF8)
			a.entryEnc = map[int]encoding.ID{}
			a.entrySelect = map[int]*string{}
			a.treeCollapsed = map[string]bool{}
			a.destExists = map[int]bool{}
			a.destConflicts = 0
			a.destChecked = ""
			a.safetyWarning = ""
			a.confirmRisks = false
			a.loadErr = ""
			a.checked = make([]bool, len(entries))
			for i := range a.checked {
				a.checked[i] = true
			}
			a.rows = nil
			a.report = nil
			a.showReport = false
			a.destPath = filepath.Dir(path)
			a.loading = false
			a.rebuild()
		})
	}()
}

func friendlyOpenError(err error, format archive.Format) string {
	if errors.Is(err, archive.ErrArchiveTooLarge) {
		return "GZ/TAR.GZ 解压后超过临时预览上限（1 GiB），或临时目录空间不足。"
	}
	if errors.Is(err, archive.ErrUnsupported) {
		if format == archive.Unknown || format == "" {
			return "不支持解压此格式。请确认文件是否为有效的压缩包。"
		}
		return fmt.Sprintf("不支持解压此格式（%s）。目前支持 ZIP、TAR、TAR.GZ/TGZ、GZ、RAR、7Z；TAR.XZ、TAR.ZST 正在加入。", strings.ToUpper(string(format)))
	}
	return "无法读取这个压缩包：" + err.Error()
}

func (a *App) rebuild() {
	src := a.sourceEnc
	if src == "" || src == encoding.Auto {
		src = a.detection.Best
	}
	if src == "" {
		src = encoding.UTF8
	}
	rows, stats := extract.Build(a.entries, extract.Options{
		Source:        src,
		Dest:          encoding.ID(a.destEnc),
		Conflict:      extract.Rename,
		PreserveTimes: a.preserveTimes,
		PreservePerms: a.preservePerms,
		SkipJunk:      a.skipJunk,
		Selected:      a.checked,
		EntryEncoding: a.entryEnc,
	})
	a.rows = rows
	a.stats = stats
	oldSafety := a.safetyWarning
	a.updateSafety()
	if a.safetyWarning != oldSafety {
		a.confirmRisks = false
	}
	// The destination was checked against names from the old encoding.
	a.destChecked = ""
}

func (a *App) setSourceChoice(id string) {
	a.sourceChoice = id
	if id == string(encoding.Auto) {
		a.sourceEnc = a.detection.Best
		if a.detection.ASCIIOnly {
			a.sourceEnc = encoding.UTF8
		}
	} else {
		a.sourceEnc = encoding.ID(id)
	}
	a.rebuild()
}

func (a *App) setFormat(id string) {
	if a.ar == nil || a.extracting {
		return
	}
	a.formatSeq++
	seq := a.formatSeq
	f := archive.Format(id)
	if f == archive.Unknown {
		f = archive.Detect(a.archivePath)
	}
	if f == a.format {
		// Selecting the format already shown also clears a failed switch,
		// so the user can return to the working preview.
		a.formatChoice = string(a.format)
		a.loadErr = ""
		a.formatLoading = false
		return
	}
	a.formatChoice = string(f)
	a.formatLoading = true
	a.loadErr = ""
	path, password := a.archivePath, a.password
	finish := func(ar archive.Archive, err error) {
		if seq != a.formatSeq {
			if err == nil {
				_ = ar.Close()
			}
			return
		}
		a.formatLoading = false
		if err != nil {
			// Keep the failed choice visible so the menu shows what was
			// tried; the archive and preview stay on the last good format.
			a.formatChoice = string(f)
			a.loadErr = "切换格式失败，仍显示之前读取的内容：" + friendlyOpenError(err, f)
			return
		}
		old := a.ar
		a.ar = ar
		a.format = f
		a.formatChoice = string(f)
		_ = old.Close()
		a.entries = ar.Entries()
		a.entryEnc = map[int]encoding.ID{}
		a.entrySelect = map[int]*string{}
		a.treeCollapsed = map[string]bool{}
		a.destChecked = ""
		a.confirmRisks = false
		a.checked = make([]bool, len(a.entries))
		for i := range a.checked {
			a.checked[i] = true
		}
		a.loadErr = ""
		a.detectAndRebuild()
	}
	if a.win == nil {
		ar, err := archive.Open(path, f, archive.OpenOptions{Password: password})
		finish(ar, err)
		return
	}
	go func() {
		ar, err := archive.Open(path, f, archive.OpenOptions{Password: password})
		a.update(func() { finish(ar, err) })
	}()
}

// formatMismatch reports that the menu shows a format whose archive could
// not be opened, so the preview still belongs to a.format.
func (a *App) formatMismatch() bool {
	return a.ar != nil && a.formatChoice != string(a.format)
}

func (a *App) detectAndRebuild() {
	det := detectEntries(a.entries)
	a.detection = det
	a.sourceChoice = string(encoding.Auto)
	a.sourceEnc = det.Best
	if det.ASCIIOnly {
		a.sourceEnc = encoding.UTF8
	}
	a.rebuild()
}

// detectEntries guesses the encoding for legacy names, while accounting for
// entries the format already marked as UTF-8. A PAX TAR can mix a Unicode
// entry with ASCII ones; looking only at the latter would wrongly report that
// the whole archive is ASCII.
func detectEntries(entries []archive.Entry) encoding.Result {
	var raws [][]byte
	hasUTF8 := false
	hasNonASCII := false
	for _, e := range entries {
		if e.NameUTF8 || e.UnicodeName != "" {
			hasUTF8 = true
			if !isASCII(e.RawName) {
				hasNonASCII = true
			}
			continue
		}
		raws = append(raws, e.RawName)
		if !isASCII(e.RawName) {
			hasNonASCII = true
		}
	}
	if len(raws) == 0 {
		if hasNonASCII {
			return encoding.Result{
				Best: encoding.UTF8, Confidence: 1,
				Reason:     "文件名已是 UTF-8，无需转换",
				Candidates: []encoding.Candidate{{ID: encoding.UTF8, Label: encoding.Label(encoding.UTF8), Score: 1}},
			}
		}
		return encoding.Result{
			Best: encoding.UTF8, Confidence: 1, ASCIIOnly: true,
			Reason:     "文件名只包含 ASCII 字符，不存在多字节编码问题",
			Candidates: []encoding.Candidate{{ID: encoding.UTF8, Label: "ASCII", Score: 1}},
		}
	}
	det := encoding.Detect(raws)
	if hasUTF8 && !det.ASCIIOnly {
		det.Reason = "部分条目已是 UTF-8；其余按 " + encoding.Label(det.Best) + " 解码"
	}
	if det.ASCIIOnly && hasUTF8 && hasNonASCII {
		det.ASCIIOnly = false
		det.Best = encoding.UTF8
		det.Confidence = 1
		det.Reason = "部分条目已是 UTF-8；其余文件名是 ASCII"
		det.Candidates = []encoding.Candidate{{ID: encoding.UTF8, Label: encoding.Label(encoding.UTF8), Score: 1}}
	}
	return det
}

func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

func (a *App) setDestination(id string) {
	a.destEnc = id
	a.rebuild()
}

// SetMode switches between repairing archives and repairing a folder.
func (a *App) SetMode(m string) {
	if a.extracting || a.folderApplying {
		return
	}
	switch appMode(m) {
	case modeArchive, modeFolder:
		a.mode = appMode(m)
	}
}

// PickFolder asks for a folder and scans it for garbled names.
func (a *App) PickFolder() {
	if runtime.GOOS != "linux" {
		a.showFolderUnsupported = true
		return
	}
	if a.win == nil || a.folderApplying {
		return
	}
	start := a.folderRoot
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "选择要修复的文件夹",
			DefaultPath: start,
			Directory:   true,
			ButtonLabel: "选择",
		})
		if err == nil && len(paths) > 0 {
			root := paths[0]
			a.update(func() { a.ScanFolder(root, false) })
		}
	}()
}

// ScanFolder lists root and plans repairs. keepUndo keeps the undo record
// across a refresh after applying or undoing.
func (a *App) ScanFolder(root string, keepUndo bool) {
	if runtime.GOOS != "linux" {
		a.showFolderUnsupported = true
		a.folderErr = ""
		return
	}
	if a.folderApplying {
		return
	}
	root = filepath.Clean(root)
	a.folderSeq++
	seq := a.folderSeq
	a.folderRoot = root
	a.folderLoading = true
	a.folderErr = ""
	if !keepUndo {
		a.folderUndo = nil
		a.folderUndoRoot = ""
		// A newly selected folder starts on the "changed" filter so huge
		// parent folders do not flood the preview with unrelated files.
		a.folderFilter = 1
	}
	recursive := a.folderRecursive
	scan := func() {
		entries, err := folder.Scan(root, recursive)
		if err != nil {
			a.update(func() {
				if seq != a.folderSeq {
					return
				}
				a.folderLoading = false
				a.folderErr = err.Error()
			})
			return
		}
		det := folder.Detect(entries)
		a.update(func() {
			if seq != a.folderSeq {
				return
			}
			a.folderEntries = entries
			a.folderPlanner = folder.NewPlanner()
			a.folderDetection = det
			a.folderSourceChoice = string(encoding.Auto)
			a.folderSourceEnc = det.Best
			if det.ASCIIOnly || a.folderSourceEnc == "" {
				a.folderSourceEnc = encoding.UTF8
			}
			a.folderEntryEnc = map[int]encoding.ID{}
			a.folderEntrySelect = map[int]*string{}
			a.folderTreeCollapsed = map[string]bool{}
			a.folderChecked = make([]bool, len(entries))
			for i := range a.folderChecked {
				a.folderChecked[i] = true
			}
			a.folderLoading = false
			a.folderErr = ""
			a.rebuildFolder()
		})
	}
	if a.win == nil {
		scan()
		return
	}
	go scan()
}

// setFolderRecursive rescans the current folder with or without subfolders.
func (a *App) setFolderRecursive(v bool) {
	a.folderRecursive = v
	if a.folderRoot != "" {
		a.ScanFolder(a.folderRoot, true)
	}
}

// rebuildFolder recomputes the folder plan. Headless tests run the plan
// inline; the real app plans in the background and coalesces rapid changes so
// the latest selection, encoding and conflict policy always win.
func (a *App) rebuildFolder() {
	if a.win == nil {
		a.folderBuildRunning = false
		a.folderBuildDirty = false
		a.folderPlanning = false
		a.folderRows, a.folderStats = a.buildFolderPlan()
		return
	}
	if a.folderBuildRunning {
		a.folderBuildDirty = true
		a.folderPlanning = true
		return
	}
	a.startFolderBuild()
}

// buildFolderPlan snapshots the inputs and builds one plan. The snapshot is
// safe to hand to a background goroutine while the UI keeps editing the app.
func (a *App) buildFolderPlan() ([]folder.Row, folder.Stats) {
	policy := folder.KeepBoth
	if a.folderConflict == "skip" {
		policy = folder.SkipExisting
	}
	entryEnc := make(map[int]encoding.ID, len(a.folderEntryEnc))
	for k, v := range a.folderEntryEnc {
		entryEnc[k] = v
	}
	selected := append([]bool(nil), a.folderChecked...)
	if a.folderPlanner == nil {
		a.folderPlanner = folder.NewPlanner()
	}
	return a.folderPlanner.Build(a.folderRoot, a.folderEntries, folder.Options{
		Source:        a.folderSourceEnc,
		EntryEncoding: entryEnc,
		Selected:      selected,
		Conflict:      policy,
	})
}

func (a *App) startFolderBuild() {
	a.folderBuildRunning = true
	a.folderBuildDirty = false
	a.folderPlanning = true
	a.folderBuildSeq++
	seq := a.folderBuildSeq
	planner := a.folderPlanner
	if planner == nil {
		planner = folder.NewPlanner()
		a.folderPlanner = planner
	}
	root := a.folderRoot
	entries := a.folderEntries
	source := a.folderSourceEnc
	policy := folder.KeepBoth
	if a.folderConflict == "skip" {
		policy = folder.SkipExisting
	}
	entryEnc := make(map[int]encoding.ID, len(a.folderEntryEnc))
	for k, v := range a.folderEntryEnc {
		entryEnc[k] = v
	}
	selected := append([]bool(nil), a.folderChecked...)
	go func() {
		rows, stats := planner.Build(root, entries, folder.Options{
			Source:        source,
			EntryEncoding: entryEnc,
			Selected:      selected,
			Conflict:      policy,
		})
		a.update(func() {
			if seq != a.folderBuildSeq {
				return
			}
			a.folderBuildRunning = false
			if a.folderBuildDirty {
				a.folderBuildDirty = false
				a.startFolderBuild()
				return
			}
			a.folderPlanning = false
			a.folderRows = rows
			a.folderStats = stats
		})
	}()
}

func (a *App) setFolderSourceChoice(id string) {
	a.folderSourceChoice = id
	if id == string(encoding.Auto) {
		a.folderSourceEnc = a.folderDetection.Best
		if a.folderDetection.ASCIIOnly || a.folderSourceEnc == "" {
			a.folderSourceEnc = encoding.UTF8
		}
	} else {
		a.folderSourceEnc = encoding.ID(id)
	}
	a.rebuildFolder()
}

func (a *App) setFolderEntryEncoding(idx int, id encoding.ID) {
	if id == "" || id == encoding.Global || id == encoding.Auto {
		delete(a.folderEntryEnc, idx)
	} else {
		a.folderEntryEnc[idx] = id
	}
	a.rebuildFolder()
}

func (a *App) folderEntrySelectValue(idx int, row folder.Row) *string {
	if p := a.folderEntrySelect[idx]; p != nil {
		return p
	}
	v := ""
	if row.Override != "" && row.Override != encoding.Global && row.Override != encoding.Auto {
		v = string(row.Override)
	}
	p := &v
	a.folderEntrySelect[idx] = p
	return p
}

func (a *App) folderSetAll(selected bool) {
	for i := range a.folderChecked {
		a.folderChecked[i] = selected
	}
	a.rebuildFolder()
}

// folderSelectNeedsRepair selects the rows whose names would change.
func (a *App) folderSelectNeedsRepair() {
	for i, r := range a.folderRows {
		if i < len(a.folderChecked) {
			a.folderChecked[i] = r.Changed && !r.Skip
		}
	}
	a.rebuildFolder()
}

func (a *App) filteredFolderRows() []int {
	q := strings.ToLower(strings.TrimSpace(a.folderQuery))
	out := make([]int, 0, len(a.folderRows))
	for i, r := range a.folderRows {
		state := previewRowState{
			selected:      r.Selected,
			active:        r.Selected,
			skip:          r.Skip,
			changedActive: r.Selected && r.Changed && !r.Skip,
			warnings:      len(r.Warnings),
		}
		if previewRowMatches(q, a.folderFilter, state,
			strings.ToValidUTF8(r.Entry.Rel, "\uFFFD"), r.Output) {
			out = append(out, i)
		}
	}
	return out
}

func (a *App) beginFolderRename() {
	if a.folderRoot == "" || a.folderApplying || a.folderLoading || a.folderPlanning {
		return
	}
	if a.folderStats.Selected == 0 || a.folderStats.Changed == 0 {
		return
	}
	a.showFolderConfirm = true
}

func (a *App) startFolderRename() {
	if a.folderRoot == "" || a.folderApplying {
		return
	}
	a.showFolderConfirm = false
	a.folderApplying = true
	root, rows := a.folderRoot, a.folderRows
	go func() {
		rep, _ := folder.Apply(root, rows)
		a.update(func() {
			a.folderApplying = false
			a.folderUndo = rep.Renames
			a.folderUndoRoot = root
			a.folderReport = rep
			a.folderReportUndo = false
			a.showFolderReport = true
			a.ScanFolder(root, true)
		})
	}()
}

func (a *App) undoFolderRename() {
	if len(a.folderUndo) == 0 || a.folderApplying {
		return
	}
	a.showFolderReport = false
	a.folderApplying = true
	root, renames := a.folderUndoRoot, a.folderUndo
	go func() {
		rep, err := folder.Undo(renames)
		a.update(func() {
			a.folderApplying = false
			if err == nil {
				a.folderUndo = nil
				a.folderUndoRoot = ""
			}
			a.folderReport = rep
			a.folderReportUndo = true
			a.showFolderReport = true
			a.ScanFolder(root, true)
		})
	}()
}

// OpenCandidates shows the encoding candidates for det and applies the
// chosen one through apply.
func (a *App) OpenCandidates(det *encoding.Result, apply func(encoding.ID)) {
	a.candidateDet = det
	a.candidateApply = apply
	a.showCandidates = true
}

func (a *App) hasEncrypted() bool {
	for _, e := range a.entries {
		if e.Encrypted {
			return true
		}
	}
	return false
}

func (a *App) setAll(selected bool) {
	for i := range a.checked {
		a.checked[i] = selected
	}
	a.rebuild()
}

func (a *App) filteredRows() []int {
	q := strings.ToLower(strings.TrimSpace(a.query))
	out := make([]int, 0, len(a.rows))
	for i, r := range a.rows {
		checked := i < len(a.checked) && a.checked[i]
		state := previewRowState{
			selected:      r.Selected,
			active:        checked,
			skip:          r.Skip,
			changedActive: r.Changed && !r.Skip,
			warnings:      len(r.Warnings),
		}
		if previewRowMatches(q, a.filter, state, r.Name, r.Naive, r.Output) {
			out = append(out, i)
		}
	}
	return out
}

func (a *App) beginExtract() {
	if a.ar == nil || a.extracting || a.formatMismatch() {
		return
	}
	if a.stats.Selected == 0 {
		a.loadErr = "没有选中要解压的文件。"
		return
	}
	if a.destPath == "" {
		a.destPath = filepath.Dir(a.archivePath)
	}
	a.refreshDestConflicts()
	a.updateSafety()
	a.confirmRisks = false
	a.showExtract = true
}

func (a *App) startExtract() {
	if a.ar == nil || a.extracting || a.formatMismatch() {
		return
	}
	if a.destPath == "" {
		a.destPath = filepath.Dir(a.archivePath)
	}
	a.refreshDestConflicts()
	a.updateSafety()
	if a.safetyWarning != "" && !a.confirmRisks {
		a.loadErr = "解压前请先确认安全提示。"
		a.showExtract = true
		return
	}
	if a.destFreeErr == nil && a.stats.Bytes > 0 && uint64(a.stats.Bytes) > a.destFree {
		a.loadErr = fmt.Sprintf("目标磁盘空间不足：需要 %s，可用 %s", humanBytes(a.stats.Bytes), humanBytes(int64(a.destFree)))
		a.showExtract = true
		return
	}
	policy := conflictPolicy(a.conflict)
	if a.hasEncrypted() && a.password == "" {
		a.loadErr = "这个压缩包已加密，请输入密码。"
		a.showExtract = true
		return
	}
	if a.password != "" && (a.format == archive.ZIP || a.format == archive.RAR || a.format == archive.SevenZ) {
		ar, err := archive.Open(a.archivePath, a.format, archive.OpenOptions{Password: a.password})
		if err != nil {
			a.loadErr = friendlyOpenError(err, a.format)
			a.showExtract = true
			return
		}
		if v, ok := ar.(archive.PasswordVerifier); ok {
			if err := v.VerifyPassword(); err != nil {
				_ = ar.Close()
				if errors.Is(err, archive.ErrBadPassword) {
					a.loadErr = "密码不正确，请重试。"
				} else {
					a.loadErr = err.Error()
				}
				a.showExtract = true
				return
			}
		}
		old := a.ar
		a.ar = ar
		_ = old.Close()
	}
	a.loadErr = ""
	ctx, cancel := context.WithCancel(context.Background())
	a.ctx = ctx
	a.cancel = cancel
	a.applyAll = false
	a.applyAllPolicy = ""
	a.conflictCh = nil
	a.conflictApplyAll = false
	a.extracting = true
	a.showExtract = false
	a.showProgress = true
	a.progress = extract.Progress{
		Total:      a.stats.Bytes,
		FilesTotal: a.stats.Files,
	}
	rows := a.rows
	ar := a.ar
	dest := a.destPath
	opt := extract.Options{
		PreserveTimes: a.preserveTimes,
		PreservePerms: a.preservePerms,
		Conflict:      policy,
		Resolve:       a.resolveConflict,
	}
	run := func() {
		rep := extract.Run(ctx, ar, rows, dest, opt, func(p extract.Progress) {
			a.update(func() {
				if a.extracting {
					a.progress = p
				}
			})
		})
		a.update(func() {
			a.extracting = false
			a.showProgress = false
			a.showConflict = false
			a.conflictCh = nil
			a.cancel = nil
			a.ctx = nil
			a.applyAll = false
			a.applyAllPolicy = ""
			a.report = &rep
			a.showReport = true
		})
	}
	if a.win == nil {
		run()
		return
	}
	go run()
}

func (a *App) pickDest() {
	if a.win == nil {
		return
	}
	start := a.destPath
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "选择解压位置",
			DefaultPath: start,
			Directory:   true,
			ButtonLabel: "选择",
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.update(func() {
			a.destPath = paths[0]
			a.confirmRisks = false
			a.refreshDestConflicts()
		})
	}()
}

func (a *App) copyReport() {
	rep := a.report
	if rep == nil {
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "解乱 Unmoji 解压报告\n")
	fmt.Fprintf(&b, "压缩包：%s\n", a.archivePath)
	fmt.Fprintf(&b, "目标目录：%s\n", a.destPath)
	fmt.Fprintf(&b, "文件：%d  目录：%d  跳过：%d  重命名：%d\n", rep.Files, rep.Dirs, rep.Skipped, rep.Renamed)
	fmt.Fprintf(&b, "写入：%s  用时：%s\n", humanBytes(rep.Written), rep.Elapsed.Round(time.Millisecond))
	if rep.Canceled {
		fmt.Fprintf(&b, "状态：已取消\n")
	}
	for _, e := range rep.Errors {
		fmt.Fprintf(&b, "失败：%s  %v\n", e.Path, e.Err)
	}
	mygo.Clipboard.WriteText(b.String())
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

func percent(p extract.Progress) float32 {
	if p.Total <= 0 {
		if p.FilesTotal > 0 {
			return 100 * float32(p.FilesDone) / float32(p.FilesTotal)
		}
		return 0
	}
	return 100 * float32(p.Done) / float32(p.Total)
}

// RetryPassword opens the pending archive with the password the user typed.
func (a *App) RetryPassword() {
	path := a.pendingPath
	if path == "" {
		return
	}
	a.showPassword = false
	a.open(path, a.password)
}

// PickArchive opens the system picker and loads the chosen archive.
func (a *App) PickArchive() {
	if a.win == nil || a.extracting {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  a.win,
			Title:   "选择压缩包",
			Filters: archiveFilters(),
		})
		if err == nil && len(paths) > 0 {
			a.Open(paths[0])
		}
	}()
}

func archiveFilters() []mygo.FileFilter {
	return []mygo.FileFilter{
		{
			Name: "压缩包",
			Extensions: []string{
				"zip", "zipx", "rar", "7z", "tar", "tgz", "gz",
				"jar", "apk", "docx", "xlsx", "pptx", "epub",
			},
			MIMETypes: []string{
				"application/zip", "application/x-zip-compressed",
				"application/vnd.rar", "application/x-rar", "application/x-rar-compressed",
				"application/x-7z-compressed",
				"application/x-tar", "application/x-compressed-tar",
				"application/gzip", "application/x-gzip",
			},
		},
		{Name: "所有文件", Extensions: []string{"*"}},
	}
}

// Reveal opens the extraction folder in the system file manager.
func (a *App) Reveal() {
	if a.destPath != "" {
		_ = mygo.Shell.OpenPath(a.destPath)
	}
}
