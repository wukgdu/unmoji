package main

import (
	"flag"
	"fmt"
	"io"
	"runtime"
	"strings"
	"time"

	"unmoji/internal/folder"
	"unmoji/internal/service"
)

type folderRowJSON struct {
	Index    int      `json:"index"`
	Original string   `json:"original"`
	Output   string   `json:"output"`
	Apply    string   `json:"apply_output"`
	Name     string   `json:"name"`
	IsDir    bool     `json:"is_dir"`
	Changed  bool     `json:"changed"`
	Selected bool     `json:"selected"`
	Skipped  bool     `json:"skipped"`
	Warnings []string `json:"warnings,omitempty"`
}

type folderScanJSON struct {
	Path       string          `json:"path"`
	Recursive  bool            `json:"recursive"`
	Entries    int             `json:"entries"`
	Source     string          `json:"source_encoding"`
	Detected   string          `json:"detected_encoding"`
	Confidence float64         `json:"confidence"`
	Reason     string          `json:"reason,omitempty"`
	Selected   int             `json:"selected"`
	Changed    int             `json:"changed"`
	Unselected int             `json:"unselected"`
	Skipped    int             `json:"skipped"`
	Warnings   int             `json:"warnings"`
	Shown      int             `json:"shown"`
	Rows       []folderRowJSON `json:"rows"`
}

type renameJSON struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type folderFixJSON struct {
	Root      string       `json:"root"`
	Renamed   int          `json:"renamed"`
	Skipped   int          `json:"skipped"`
	Errors    []errorJSON  `json:"errors,omitempty"`
	Renames   []renameJSON `json:"renames,omitempty"`
	ElapsedMS int64        `json:"elapsed_ms"`
}

func folderRowStatus(r folder.Row) string {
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

func showFolderRow(r folder.Row, all bool) bool {
	if all {
		return true
	}
	return r.Changed || len(r.Warnings) > 0 || r.Skip
}

func folderRow(r folder.Row) folderRowJSON {
	return folderRowJSON{
		Index:    r.Entry.Index,
		Original: strings.ToValidUTF8(r.Entry.Rel, "\uFFFD"),
		Output:   r.Output,
		Apply:    r.ApplyOutput,
		Name:     r.Name,
		IsDir:    r.Entry.IsDir,
		Changed:  r.Changed,
		Selected: r.Selected,
		Skipped:  r.Skip,
		Warnings: r.Warnings,
	}
}

func printFolderRow(w io.Writer, r folder.Row) {
	original := strings.ToValidUTF8(r.Entry.Rel, "\uFFFD")
	output := r.Output
	if output == "" {
		output = "（将跳过）"
	}
	line := fmt.Sprintf("[%s] %s", folderRowStatus(r), original)
	if output != original {
		line += " -> " + output
	}
	if len(r.Warnings) > 0 {
		line += "（" + strings.Join(r.Warnings, "；") + "）"
	}
	fmt.Fprintln(w, line)
}

func runFolderCommand(command string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintf(stderr, "用法: unmoji-cli %s <文件夹> [选项]\n", command)
		fs.PrintDefaults()
	}
	noRecursive := fs.Bool("no-recursive", false, "只处理当前文件夹，不扫描子目录")
	sourceFlag := fs.String("encoding", "auto", "源编码: auto 或 utf-8、gbk、big5、shift_jis 等")
	conflictFlag := fs.String("conflict", "rename", "目标已存在时: rename（保留两者）、skip（跳过）")
	all := fs.Bool("all", false, "显示所有条目（默认只显示有变化、警告或跳过的条目）")
	jsonOut := fs.Bool("json", false, "输出 JSON")
	dryRun := false
	if command == "fix" {
		fs.BoolVar(&dryRun, "dry-run", false, "只预览，不执行重命名")
	}
	if code, ok := parseFlags(fs, args, stderr); !ok {
		return code
	}
	if command == "scan" {
		dryRun = true
	}
	if runtime.GOOS != "linux" {
		return fail(stderr, "文件夹模式目前仅支持 Linux")
	}
	source, err := parseEncodingFlag(*sourceFlag, true)
	if err != nil {
		return fail(stderr, "%v", err)
	}
	conflictName := strings.ToLower(strings.TrimSpace(*conflictFlag))
	var policy folder.ConflictPolicy
	switch conflictName {
	case "rename", "keepboth", "keep-both":
		policy = folder.KeepBoth
	case "skip":
		policy = folder.SkipExisting
	default:
		return fail(stderr, "未知冲突策略 %q（支持 rename、skip）", *conflictFlag)
	}
	root := fs.Arg(0)
	entries, err := folder.Scan(root, !*noRecursive)
	if err != nil {
		return fail(stderr, "%v", err)
	}
	det := folder.Detect(entries)
	resolved := service.ResolveSourceEncoding(det, source)
	rows, stats := folder.Build(root, entries, folder.Options{
		Source:   resolved,
		Conflict: policy,
	})
	if command == "fix" && !dryRun {
		if stats.Changed == 0 || stats.Selected == 0 {
			if *jsonOut {
				if err := writeJSON(stdout, folderFixJSON{Root: root}); err != nil {
					return fail(stderr, "写入 JSON 失败: %v", err)
				}
			} else {
				fmt.Fprintln(stdout, "没有需要修复的名称。")
			}
			return 0
		}
		rep, _ := folder.Apply(root, rows)
		if *jsonOut {
			out := folderFixJSON{
				Root:      root,
				Renamed:   rep.Renamed,
				Skipped:   rep.Skipped,
				ElapsedMS: rep.Elapsed.Milliseconds(),
			}
			for _, e := range rep.Errors {
				out.Errors = append(out.Errors, errorJSON{Path: e.Path, Error: e.Err.Error()})
			}
			for _, r := range rep.Renames {
				out.Renames = append(out.Renames, renameJSON{From: r.From, To: r.To})
			}
			if err := writeJSON(stdout, out); err != nil {
				return fail(stderr, "写入 JSON 失败: %v", err)
			}
		} else {
			statusText := "重命名完成"
			if len(rep.Errors) > 0 {
				if rep.Renamed > 0 {
					statusText = "部分失败"
				} else {
					statusText = "重命名失败"
				}
			}
			fmt.Fprintf(stdout, "%s: %d 个名称 · 跳过 %d · 用时 %s\n",
				statusText, rep.Renamed, rep.Skipped, rep.Elapsed.Round(time.Millisecond))
			for _, r := range rep.Renames {
				fmt.Fprintf(stdout, "%s -> %s\n", r.From, r.To)
			}
			for _, e := range rep.Errors {
				fmt.Fprintf(stderr, "失败: %s — %s\n", e.Path, errorText(e.Err))
			}
		}
		if len(rep.Errors) > 0 {
			return 1
		}
		return 0
	}

	shown := make([]folder.Row, 0, len(rows))
	for _, r := range rows {
		if showFolderRow(r, *all) {
			shown = append(shown, r)
		}
	}
	if *jsonOut {
		out := folderScanJSON{
			Path:       root,
			Recursive:  !*noRecursive,
			Entries:    stats.Total,
			Source:     string(resolved),
			Detected:   string(det.Best),
			Confidence: det.Confidence,
			Reason:     det.Reason,
			Selected:   stats.Selected,
			Changed:    stats.Changed,
			Unselected: stats.Unselected,
			Skipped:    stats.Skipped,
			Warnings:   stats.Warnings,
			Shown:      len(shown),
			Rows:       make([]folderRowJSON, len(shown)),
		}
		for i, r := range shown {
			out.Rows[i] = folderRow(r)
		}
		if err := writeJSON(stdout, out); err != nil {
			return fail(stderr, "写入 JSON 失败: %v", err)
		}
		return 0
	}
	fmt.Fprintf(stdout, "文件夹: %s\n", root)
	if *noRecursive {
		fmt.Fprintln(stdout, "范围: 仅当前文件夹")
	} else {
		fmt.Fprintln(stdout, "范围: 包含子目录")
	}
	fmt.Fprintf(stdout, "条目: %d\n", stats.Total)
	fmt.Fprintf(stdout, "源编码: %s", sourceLabel(source, resolved, det.Confidence))
	if det.Reason != "" {
		fmt.Fprintf(stdout, "（%s）", det.Reason)
	}
	fmt.Fprintln(stdout)
	fmt.Fprintf(stdout, "计划: 已选 %d/%d · 修复 %d · 未选 %d · 跳过 %d · 警告 %d\n",
		stats.Selected, stats.Total, stats.Changed, stats.Unselected, stats.Skipped, stats.Warnings)
	if len(shown) == 0 {
		fmt.Fprintln(stdout, "没有需要修复或警告的条目。")
		return 0
	}
	for _, r := range shown {
		printFolderRow(stdout, r)
	}
	if command == "fix" && dryRun {
		fmt.Fprintln(stdout, "（dry-run：未执行重命名）")
	}
	return 0
}
