package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"unmoji/internal/encoding"
	"unmoji/internal/extract"
	"unmoji/internal/service"
)

type inspectRowJSON struct {
	Index    int      `json:"index"`
	Original string   `json:"original"`
	Output   string   `json:"output"`
	DiskName string   `json:"disk_name,omitempty"`
	IsDir    bool     `json:"is_dir"`
	Changed  bool     `json:"changed"`
	Selected bool     `json:"selected"`
	Skipped  bool     `json:"skipped"`
	Warnings []string `json:"warnings,omitempty"`
	Size     int64    `json:"size"`
}

type inspectJSON struct {
	Path       string           `json:"path"`
	Format     string           `json:"format"`
	Entries    int              `json:"entries"`
	Source     string           `json:"source_encoding"`
	Detected   string           `json:"detected_encoding"`
	Confidence float64          `json:"confidence"`
	Reason     string           `json:"reason,omitempty"`
	Selected   int              `json:"selected"`
	Changed    int              `json:"changed"`
	Skipped    int              `json:"skipped"`
	Warnings   int              `json:"warnings"`
	Bytes      int64            `json:"bytes"`
	Shown      int              `json:"shown"`
	Rows       []inspectRowJSON `json:"rows"`
}

func archiveRowStatus(r extract.Row) string {
	switch {
	case !r.Selected:
		return "未选"
	case r.Skip:
		return "跳过"
	case len(r.Warnings) > 0:
		return "警告"
	case r.Changed:
		return "修复"
	default:
		return "正常"
	}
}

func showArchiveRow(r extract.Row, all bool) bool {
	if all {
		return true
	}
	return r.Changed || len(r.Warnings) > 0 || r.Skip
}

func inspectRow(r extract.Row) inspectRowJSON {
	return inspectRowJSON{
		Index:    r.Entry.Index,
		Original: r.Naive,
		Output:   r.Output,
		DiskName: r.DiskName,
		IsDir:    r.Entry.IsDir,
		Changed:  r.Changed,
		Selected: r.Selected,
		Skipped:  r.Skip,
		Warnings: r.Warnings,
		Size:     r.Entry.Size,
	}
}

func runInspect(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("inspect", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "用法: unmoji-cli inspect <压缩包> [选项]")
		fs.PrintDefaults()
	}
	formatFlag := fs.String("format", "auto", "压缩包格式: auto、zip、tar、tar.gz/tgz、gz、rar、7z")
	passwordFile := fs.String("password-file", "", "密码文件路径；- 表示从标准输入读取")
	sourceFlag := fs.String("encoding", "auto", "源编码: auto 或 utf-8、gbk、big5、shift_jis 等")
	destFlag := fs.String("dest-encoding", "utf-8", "写入磁盘时使用的目的编码")
	noSkipJunk := fs.Bool("no-skip-junk", false, "不跳过 __MACOSX、.DS_Store 等系统文件")
	all := fs.Bool("all", false, "显示所有条目（默认只显示有变化、警告或跳过的条目）")
	jsonOut := fs.Bool("json", false, "输出 JSON")
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	format, err := parseFormatFlag(*formatFlag)
	if err != nil {
		return fail(stderr, "%v", err)
	}
	source, err := parseEncodingFlag(*sourceFlag, true)
	if err != nil {
		return fail(stderr, "%v", err)
	}
	dest, err := parseEncodingFlag(*destFlag, false)
	if err != nil {
		return fail(stderr, "%v", err)
	}
	path := fs.Arg(0)
	opened, _, err := openForCLI(path, format, *passwordFile, stdin)
	if err != nil {
		return fail(stderr, "%s", errorText(err))
	}
	defer opened.Archive.Close()

	rows, stats := service.PlanArchive(opened.Entries, service.ArchivePlanOptions{
		Detection:     opened.Detection,
		Source:        source,
		Dest:          dest,
		Conflict:      extract.Rename,
		PreserveTimes: true,
		PreservePerms: true,
		SkipJunk:      !*noSkipJunk,
	})
	resolvedSource := service.ResolveSourceEncoding(opened.Detection, source)
	shown := make([]extract.Row, 0, len(rows))
	for _, r := range rows {
		if showArchiveRow(r, *all) {
			shown = append(shown, r)
		}
	}
	if *jsonOut {
		out := inspectJSON{
			Path:       opened.Path,
			Format:     string(opened.Format),
			Entries:    stats.Total,
			Source:     string(resolvedSource),
			Detected:   string(opened.Detection.Best),
			Confidence: opened.Detection.Confidence,
			Reason:     opened.Detection.Reason,
			Selected:   stats.Selected,
			Changed:    stats.Changed,
			Skipped:    stats.Skipped,
			Warnings:   stats.Warnings,
			Bytes:      stats.Bytes,
			Shown:      len(shown),
			Rows:       make([]inspectRowJSON, len(shown)),
		}
		for i, r := range shown {
			out.Rows[i] = inspectRow(r)
		}
		if err := writeJSON(stdout, out); err != nil {
			return fail(stderr, "写入 JSON 失败: %v", err)
		}
		return 0
	}

	fmt.Fprintf(stdout, "压缩包: %s\n", opened.Path)
	fmt.Fprintf(stdout, "格式: %s\n", opened.Format)
	fmt.Fprintf(stdout, "条目: %d\n", stats.Total)
	fmt.Fprintf(stdout, "源编码: %s", sourceLabel(source, resolvedSource, opened.Detection.Confidence))
	if opened.Detection.Reason != "" {
		fmt.Fprintf(stdout, "（%s）", opened.Detection.Reason)
	}
	fmt.Fprintln(stdout)
	fmt.Fprintf(stdout, "预览: 已选 %d · 修复 %d · 跳过 %d · 警告 %d · 大小 %s\n",
		stats.Selected, stats.Changed, stats.Skipped, stats.Warnings, service.HumanBytes(stats.Bytes))
	if len(shown) == 0 {
		fmt.Fprintln(stdout, "没有需要修复或警告的条目。")
		return 0
	}
	for _, r := range shown {
		printArchiveRow(stdout, r)
	}
	return 0
}

func sourceLabel(choice, resolved encoding.ID, confidence float64) string {
	if choice == "" || choice == encoding.Auto {
		return fmt.Sprintf("%s（自动检测，置信度 %d%%）", encoding.Label(resolved), int(confidence*100+0.5))
	}
	return fmt.Sprintf("%s（手动选择）", encoding.Label(resolved))
}

func printArchiveRow(w io.Writer, r extract.Row) {
	original := r.Naive
	if original == "" {
		original = "（空）"
	}
	output := r.Output
	if output == "" {
		output = "（将跳过）"
	}
	if r.Entry.IsDir {
		output += "/"
	}
	line := fmt.Sprintf("[%s] %s", archiveRowStatus(r), original)
	if output != original && output != original+"/" {
		line += " -> " + output
	}
	if len(r.Warnings) > 0 {
		line += "（" + strings.Join(r.Warnings, "；") + "）"
	}
	fmt.Fprintln(w, line)
}

type extractJSON struct {
	Path        string      `json:"path"`
	Destination string      `json:"destination"`
	Files       int         `json:"files"`
	Dirs        int         `json:"dirs"`
	Skipped     int         `json:"skipped"`
	Renamed     int         `json:"renamed"`
	Written     int64       `json:"written"`
	Errors      []errorJSON `json:"errors,omitempty"`
	Canceled    bool        `json:"canceled"`
	ElapsedMS   int64       `json:"elapsed_ms"`
}

func runExtract(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("extract", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "用法: unmoji-cli extract <压缩包> [选项]")
		fs.PrintDefaults()
	}
	formatFlag := fs.String("format", "auto", "压缩包格式: auto、zip、tar、tar.gz/tgz、gz、rar、7z")
	passwordFile := fs.String("password-file", "", "密码文件路径；- 表示从标准输入读取")
	sourceFlag := fs.String("encoding", "auto", "源编码: auto 或 utf-8、gbk、big5、shift_jis 等")
	destFlag := fs.String("dest-encoding", "utf-8", "写入磁盘时使用的目的编码")
	outputFlag := fs.String("output", "", "解压目标目录（默认是压缩包所在目录）")
	conflictFlag := fs.String("conflict", "rename", "同名冲突处理: rename、overwrite、skip、ask")
	noPreserveTimes := fs.Bool("no-preserve-times", false, "不保留修改时间")
	noPreservePerms := fs.Bool("no-preserve-perms", false, "不保留文件权限")
	noSkipJunk := fs.Bool("no-skip-junk", false, "不跳过 __MACOSX、.DS_Store 等系统文件")
	onlyChanged := fs.Bool("only-changed", false, "只解压文件名被修复的条目")
	yes := fs.Bool("yes", false, "确认通过解压安全限制并继续")
	jsonOut := fs.Bool("json", false, "输出 JSON")
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	format, err := parseFormatFlag(*formatFlag)
	if err != nil {
		return fail(stderr, "%v", err)
	}
	source, err := parseEncodingFlag(*sourceFlag, true)
	if err != nil {
		return fail(stderr, "%v", err)
	}
	destEnc, err := parseEncodingFlag(*destFlag, false)
	if err != nil {
		return fail(stderr, "%v", err)
	}
	conflictName := strings.ToLower(strings.TrimSpace(*conflictFlag))
	switch conflictName {
	case "rename", "overwrite", "skip", "ask":
	default:
		return fail(stderr, "未知冲突策略 %q（支持 rename、overwrite、skip、ask）", *conflictFlag)
	}
	policy := service.ParseConflictPolicy(conflictName)

	path := fs.Arg(0)
	opened, password, err := openForCLI(path, format, *passwordFile, stdin)
	if err != nil {
		return fail(stderr, "%s", errorText(err))
	}
	defer opened.Archive.Close()

	planOpt := service.ArchivePlanOptions{
		Detection:     opened.Detection,
		Source:        source,
		Dest:          destEnc,
		Conflict:      policy,
		PreserveTimes: !*noPreserveTimes,
		PreservePerms: !*noPreservePerms,
		SkipJunk:      !*noSkipJunk,
	}
	var selected []bool
	if *onlyChanged {
		probe, _ := service.PlanArchive(opened.Entries, planOpt)
		selected = make([]bool, len(opened.Entries))
		for i, r := range probe {
			selected[i] = r.Changed && !r.Skip && r.Selected
		}
		planOpt.Selected = selected
	}
	rows, stats := service.PlanArchive(opened.Entries, planOpt)
	if stats.Selected == 0 {
		return fail(stderr, "没有可解压的条目")
	}
	if service.HasEncrypted(opened.Entries) && password == "" {
		return fail(stderr, "压缩包包含加密条目，请使用 --password-file 提供密码")
	}
	if warning := service.SafetyWarning(stats.Selected, stats.Bytes, opened.Size); warning != "" && !*yes {
		fmt.Fprintf(stderr, "安全提示: %s\n确认继续请加 --yes。\n", warning)
		return 1
	}

	destDir := *outputFlag
	if destDir == "" {
		destDir = filepath.Dir(opened.Path)
	}
	destDir = filepath.Clean(destDir)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return fail(stderr, "创建目标目录失败: %v", err)
	}
	status := service.InspectDestination(destDir, rows, nil)
	if status.FreeErr == nil && stats.Bytes > 0 && uint64(stats.Bytes) > status.Free {
		return fail(stderr, "目标磁盘空间不足：需要 %s，可用 %s",
			service.HumanBytes(stats.Bytes), service.HumanBytes(int64(status.Free)))
	}
	if !*jsonOut && status.Conflicts > 0 {
		fmt.Fprintf(stdout, "目标目录已有 %d 个同名文件，冲突策略: %s\n", status.Conflicts, conflictName)
	}

	var askReader *bufio.Reader
	resolve := func(path string) extract.Decision {
		if askReader == nil {
			askReader = bufio.NewReader(stdin)
		}
		for {
			fmt.Fprintf(stderr, "目标已存在: %s\n选择 [o]覆盖 / [s]跳过 / [r]重命名 / [c]取消: ", path)
			line, err := askReader.ReadString('\n')
			if err != nil && strings.TrimSpace(line) == "" {
				return extract.DecisionCancel
			}
			switch strings.ToLower(strings.TrimSpace(line)) {
			case "o", "overwrite":
				return extract.DecisionOverwrite
			case "s", "skip":
				return extract.DecisionSkip
			case "r", "rename", "":
				return extract.DecisionRename
			case "c", "cancel":
				return extract.DecisionCancel
			}
		}
	}
	extractOpt := extract.Options{
		Source:        service.ResolveSourceEncoding(opened.Detection, source),
		Dest:          destEnc,
		Conflict:      policy,
		PreserveTimes: !*noPreserveTimes,
		PreservePerms: !*noPreservePerms,
		SkipJunk:      !*noSkipJunk,
		Selected:      selected,
	}
	if policy == extract.Ask {
		extractOpt.Resolve = resolve
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	rep := extract.Run(ctx, opened.Archive, rows, destDir, extractOpt, nil)

	if *jsonOut {
		out := extractJSON{
			Path:        opened.Path,
			Destination: destDir,
			Files:       rep.Files,
			Dirs:        rep.Dirs,
			Skipped:     rep.Skipped,
			Renamed:     rep.Renamed,
			Written:     rep.Written,
			Canceled:    rep.Canceled,
			ElapsedMS:   rep.Elapsed.Milliseconds(),
		}
		for _, e := range rep.Errors {
			out.Errors = append(out.Errors, errorJSON{Path: e.Path, Error: e.Err.Error()})
		}
		if err := writeJSON(stdout, out); err != nil {
			return fail(stderr, "写入 JSON 失败: %v", err)
		}
	} else {
		statusText := "解压完成"
		if rep.Canceled {
			statusText = "已取消"
		} else if len(rep.Errors) > 0 {
			statusText = "部分失败"
		}
		fmt.Fprintf(stdout, "%s: %d 个文件 · %d 个目录 · 跳过 %d · 重命名 %d · 写入 %s · 用时 %s\n",
			statusText, rep.Files, rep.Dirs, rep.Skipped, rep.Renamed,
			service.HumanBytes(rep.Written), rep.Elapsed.Round(time.Millisecond))
		for _, e := range rep.Errors {
			fmt.Fprintf(stderr, "失败: %s — %s\n", e.Path, errorText(e.Err))
		}
	}
	if rep.Canceled || len(rep.Errors) > 0 {
		return 1
	}
	return 0
}
