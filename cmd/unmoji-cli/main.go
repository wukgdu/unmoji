package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"unmoji/internal/archive"
	"unmoji/internal/encoding"
	"unmoji/internal/service"
)

// version is replaced by release builds through -ldflags.
var version = "0.4.0"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	switch args[0] {
	case "inspect":
		return runInspect(args[1:], stdin, stdout, stderr)
	case "extract":
		return runExtract(args[1:], stdin, stdout, stderr)
	case "scan":
		return runFolderCommand("scan", args[1:], stdout, stderr)
	case "fix":
		return runFolderCommand("fix", args[1:], stdout, stderr)
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, "unmoji-cli "+version)
		return 0
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "未知命令: %s\n\n", args[0])
		usage(stderr)
		return 2
	}
}

func usage(w io.Writer) {
	fmt.Fprint(w, `解乱 Unmoji 命令行工具

用法:
  unmoji-cli inspect <压缩包> [选项]   预览修复后的文件名，不写入文件
  unmoji-cli extract <压缩包> [选项]   按修复后的名字解压压缩包
  unmoji-cli scan <文件夹> [选项]      预览文件夹重命名计划，不重命名
  unmoji-cli fix <文件夹> [选项]       原地重命名文件夹中的乱码名称
  unmoji-cli version                   显示版本
  unmoji-cli help                      显示帮助

各命令的选项:
  unmoji-cli inspect -h
  unmoji-cli extract -h
  unmoji-cli scan -h
  unmoji-cli fix -h

密码请使用 --password-file 指定文本文件；--password-file - 表示从标准输入读取。
`)
}

func fail(w io.Writer, format string, args ...any) int {
	fmt.Fprintf(w, "错误: "+format+"\n", args...)
	return 1
}

func errorText(err error) string {
	switch {
	case errors.Is(err, archive.ErrPasswordRequired):
		return "需要密码：请用 --password-file 指定密码文件（- 表示从标准输入读取）"
	case errors.Is(err, archive.ErrBadPassword):
		return "密码不正确"
	case errors.Is(err, archive.ErrArchiveTooLarge):
		return "GZ/TAR.GZ 解压后超过临时预览上限（1 GiB），或临时目录空间不足"
	case errors.Is(err, archive.ErrUnsupported):
		return "不支持此格式"
	default:
		return err.Error()
	}
}

func parseFormatFlag(s string) (archive.Format, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "auto":
		return archive.Unknown, nil
	case "zip", "zipx":
		return archive.ZIP, nil
	case "tar":
		return archive.TAR, nil
	case "tar.gz", "targz", "tgz":
		return archive.TARGZ, nil
	case "gz", "gzip":
		return archive.GZ, nil
	case "rar":
		return archive.RAR, nil
	case "7z", "7zip":
		return archive.SevenZ, nil
	default:
		return archive.Unknown, fmt.Errorf("未知格式 %q（支持 auto、zip、tar、tar.gz/tgz、gz、rar、7z）", s)
	}
}

func parseEncodingFlag(s string, allowAuto bool) (encoding.ID, error) {
	id := strings.ToLower(strings.TrimSpace(s))
	switch id {
	case "", "auto":
		if allowAuto {
			return encoding.Auto, nil
		}
		return encoding.UTF8, nil
	case "utf8":
		id = string(encoding.UTF8)
	case "shift-jis", "sjis", "cp932":
		id = string(encoding.ShiftJIS)
	case "latin1", "latin-1":
		id = string(encoding.ISO88591)
	}
	enc := encoding.ID(id)
	if enc == encoding.Auto && !allowAuto {
		return encoding.UTF8, nil
	}
	if _, ok := encoding.Lookup(enc); !ok {
		return "", fmt.Errorf("未知编码 %q", s)
	}
	return enc, nil
}

func readPasswordFile(path string, stdin io.Reader) (string, error) {
	if path == "" {
		return "", nil
	}
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(data), "\r\n"), nil
}

func openForCLI(path string, format archive.Format, passwordFile string, stdin io.Reader) (*service.OpenedArchive, string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, "", err
	}
	if info.IsDir() {
		return nil, "", errors.New("这是一个文件夹，请使用 scan 或 fix 命令")
	}
	password, err := readPasswordFile(passwordFile, stdin)
	if err != nil {
		return nil, "", fmt.Errorf("读取密码文件: %w", err)
	}
	opened, err := service.OpenArchive(path, format, password)
	if err != nil {
		return nil, password, err
	}
	if password != "" {
		if v, ok := opened.Archive.(archive.PasswordVerifier); ok {
			if err := v.VerifyPassword(); err != nil {
				_ = opened.Archive.Close()
				return nil, password, err
			}
		}
	}
	return opened, password, nil
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

type errorJSON struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// parseAny accepts flags before or after the positional argument, matching the
// usage examples where options follow the archive or folder path.
func parseAny(fs *flag.FlagSet, args []string) error {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if len(a) < 2 || a[0] != '-' {
			positional = append(positional, a)
			continue
		}
		flags = append(flags, a)
		name := strings.TrimLeft(a, "-")
		hasValue := false
		if eq := strings.IndexByte(name, '='); eq >= 0 {
			name = name[:eq]
			hasValue = true
		}
		f := fs.Lookup(name)
		if f == nil || hasValue {
			continue
		}
		if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
			continue
		}
		if i+1 < len(args) {
			flags = append(flags, args[i+1])
			i++
		}
	}
	return fs.Parse(append(flags, positional...))
}

func parseFlags(fs *flag.FlagSet, args []string, stderr io.Writer) (int, bool) {
	fs.SetOutput(stderr)
	if err := parseAny(fs, args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, false
		}
		return 2, false
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return 2, false
	}
	return 0, true
}
