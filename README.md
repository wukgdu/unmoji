# 解乱 Unmoji

[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/unmoji)

把压缩包或文件夹里因编码错误而乱码的文件名，先预览、再安全地解压或原地重命名，同时保留文件原有属性。

![解乱 Unmoji：压缩包](docs/screenshots/unmoji_x.png)
![解乱 Unmoji：文件夹](docs/screenshots/unmoji_folder.png)

- Go 1.27+
- MyGo 原生 UI（无 WebView）
- Lobe MyGo 组件库

更新日志：[CHANGELOG.md](CHANGELOG.md)

## 文档

- [原理](docs/原理.md)：压缩包内部结构、文件名编码、解压流程与压缩原理。
- [检测方法](docs/检测方法.md)：压缩包格式检测与文件名编码检测的实现细节。

## 安装运行

根据操作系统和架构选择安装包。安装后可在应用菜单里打开 `Unmoji`，或在 Linux 终端运行 `unmoji`。

使用 `install.sh` 安装时，`unmoji` 位于 `~/.local/bin`，需要该目录在 `PATH` 中。

Linux 上安装 deb/rpm 或运行 `build/linux-amd64/install.sh` 后，系统启动器、任务栏和全局菜单才会稳定显示应用图标。

打开界面后，在“压缩包”模式中拖入或选择压缩包；或切换到“文件夹”模式，拖入或选择文件夹。如果文件夹本身的名称也需要修复，请选择它的上层文件夹，让该文件夹出现在预览列表里。

Linux 上也可以直接打开一个压缩包：

```bash
unmoji /path/to/archive.zip
```

## 命令行版本

同一套核心逻辑还提供 `unmoji-cli`，不依赖 MyGo、GTK 或桌面环境，适合服务器、SSH 和自动化脚本：

```bash
go build -o unmoji-cli ./cmd/unmoji-cli

unmoji-cli inspect archive.zip
unmoji-cli extract archive.zip --output ./out
unmoji-cli scan ./parent
unmoji-cli fix ./parent --dry-run
unmoji-cli fix ./parent
```

- `inspect` / `scan` 只预览，不写文件；
- `extract` 默认使用修复后的名字解压，支持 `--conflict rename|overwrite|skip|ask`、`--only-changed`、`--yes`；
- `fix` 原地重命名，支持 `--no-recursive`（只处理当前层级）、`--conflict rename|skip` 和 `--dry-run`；
- 密码通过 `--password-file` 传入，`--password-file -` 从标准输入读取，避免密码出现在进程列表中；
- 所有命令都支持 `--json`，便于脚本处理；
- 文件夹命令和 GUI 一样目前只支持 Linux。

`unmoji-cli <命令> -h` 可以查看具体选项。

## 开发运行

```bash
go run .
```

也可以直接打开一个压缩包：

```bash
go run . /path/to/archive.zip
```

开发时建议使用 MyGo 的 CLI：

```bash
go tool mygo dev
```

打包：

```bash
go tool mygo build
```

产物写入 `build/`（每个平台一个目录）。`mygo.json` 描述应用名、标识符、版本、图标、文件关联和 Linux 打包信息；`resources/icon.png` 是应用图标。

命令行版本：

```bash
go build ./cmd/unmoji-cli
```

也可以一次构建当前平台的桌面版和 CLI：

```bash
./scripts/build.sh
```

MyGo 桌面版产物在 `build/` 下，CLI 可执行文件是仓库根目录的 `unmoji-cli`。

发布时 CI 会同时构建 MyGo GUI 安装包和 `unmoji-cli` 的 Linux/Windows/macOS 二进制压缩包。

Linux 原生 UI 需要 GTK 3，`linux.webview` 已设为 `false`，因此打包出的 Debian/RPM 包不会依赖 WebKitGTK。Windows 无需 WebView2。

## 渲染设置

默认使用 CPU 渲染。右上角“设置”里可以切换为 GPU 渲染；GPU 更快，但在部分显卡/驱动上可能花屏、闪烁或崩溃，保存后需要重启应用。

配置保存在系统配置目录的 `unmoji/settings.json`。如果切换 GPU 后无法正常启动，可以用 `MYGO_GPU=0 unmoji` 强制 CPU 启动。

## 压缩包模式

默认模式，直接从压缩包读取目录，在解压时把乱码文件名修复成正确的名字：

1. 在顶部选择“压缩包”；
2. 拖入压缩包，或点击选择文件；
3. 自动识别压缩包格式和源编码，也可以手动切换格式或指定编码；
4. 预览原始名和修复后的名字，勾选要解压的条目，必要时逐行指定源编码；
5. 点击“开始解压”，每次确认解压位置和同名冲突策略；
6. 解压完成后查看报告。

原压缩包不会被修改。解压时可以保留修改时间、Unix 权限和符号链接；加密 ZIP/RAR/7Z 会提示输入密码。支持 ZIP、TAR、TAR.GZ/TGZ、GZ、RAR、7Z，更多格式见“当前支持”。

## 文件夹模式（Linux）

除了从压缩包修复，也可以直接修复已经解压到磁盘上的乱码文件夹和文件名：

1. 在顶部切换到“文件夹”；
2. 选择文件夹，可勾选“包含子目录”；如果要修复的是当前文件夹本身的名称，请选择它的父文件夹；
3. 预览默认筛选“有变化”，检查“当前路径”和“修复后路径”，必要时逐行指定源编码；
4. 确认后原地重命名。

只修改文件名，不移动文件，也不修改文件内容。重名时默认保留两者，可以在“已有同名文件时”里改为“跳过此文件”；完成页和底部都可以撤销本次运行中的重命名。

Linux 文件名以原始字节保存，因此 GBK、GB18030、Shift_JIS、Big5 等旧编码通常可以直接还原。不同解压工具对旧编码名字的处理不同，结果也不一样。

### 不同解压工具的结果

能不能修，取决于解压工具把原始字节转成 Unicode 时用了什么编码：

| 解压方式 | 磁盘上的结果 | 文件夹模式 |
| --- | --- | --- |
| Linux `unzip` / `7z x` | 保留原始字节 | ✅ 直接按源编码还原 |
| Ark（libarchive） | CP437 解码后的 UTF-8 Unicode | ✅ CP437 反向桥接 |
| File Roller 等 libarchive GUI | 通常与 Ark 相同 | ✅ 大概率可还原 |
| Windows 资源管理器 / 7-Zip / WinRAR | 按系统 ANSI 代码页写成 Unicode | 取决于代码页，见下 |
| 正确写入 UTF-8 的压缩包 | 名字已经正确 | 不需要修复 |
| 写入 `?` / `�` 的工具 | 原始字节已丢失 | ❌ 无法完全恢复 |

目前自动尝试的桥接编码：

```text
CP437 / CP850 / CP1252 / Latin-1 / CP936（GBK）
```

中文 Windows 常见 ANSI 代码页是 CP936（GBK）：

- 压缩包本身是 GBK → 解压出来通常已经是正确中文，不需要修；
- 压缩包是 Shift-JIS、Big5、EUC-KR → 可能被 CP936 错误解码，文件夹模式会用 CP936 反向桥接尝试还原。

尚未自动支持的桥接编码：

```text
CP950（Big5）
CP932（Shift-JIS）
CP949（韩文）
```

已经有 `�` 或 `?` 替换字符的名字，原始字节可能已经丢失，无法完全恢复。

## 当前支持

| 能力 | 状态 |
| --- | --- |
| MyGo 桌面版 | ✅ |
| CLI 命令行版（Linux / Windows / macOS） | ✅ |
| 拖放 / 文件选择 | ✅ |
| 文件夹模式（Linux） | ✅ 原地重命名，不改文件内容 |
| 文件夹递归扫描 | ✅ 可选包含子目录 |
| 重命名冲突 | ✅ 重名时保留两者 / 跳过 |
| 撤销重命名 | ✅ 本次运行内 |
| 自动识别格式 | ✅ 按 magic bytes + 扩展名 |
| 手动切换格式 | ✅ 下拉菜单 |
| ZIP / ZIP64 | ✅ |
| TAR | ✅ |
| TAR.GZ / TGZ | ✅ |
| GZ 单文件 | ✅ |
| RAR（RAR4/RAR5、多卷） | ✅ 只读 |
| 7Z | ✅ 只读 |
| 加密 RAR / 7Z | ✅ 打开时或解压时输入密码 |
| 加密 ZIP（ZipCrypto/AES） | ✅ 解压时输入密码 |
| TAR.BZ2 / TAR.XZ / TAR.ZST | ⏳ 计划中 |
| 自动检测源编码 | ✅ 置信度 + Top 5 候选 |
| 源/目的编码手动选择 | ✅ |
| 预览原始名 / 修复名 | ✅ |
| 搜索、过滤、全选 | ✅ |
| 平铺 / 树形视图 | ✅ |
| 逐条指定编码 | ✅ 源编码列下拉 |
| 仅解压选中条目 | ✅ |
| 每次询问解压位置 | ✅ 默认压缩包所在文件夹 |
| 保留修改时间 / 权限 | ✅ |
| 符号链接 | ✅ 安全校验后重建 |
| 硬链接 | ⏳ 暂跳过并提示 |
| 路径穿越 / 非法字符防护 | ✅ |
| 同名冲突 | ✅ 覆盖 / 跳过 / 重命名 / 逐文件询问 |
| 应用到所有冲突 | ✅ 询问时可勾选，统一处理本次解压 |
| 目标已存在提示 | ✅ 预览列与确认框 |
| 解压安全 | ✅ 条目数/总大小/压缩比提示、磁盘空间检查 |
| 进度、取消、错误汇总 | ✅ |

## 目录

```
main.go                    MyGo 桌面版入口、窗口、拖放
cmd/unmoji-cli/            命令行版入口（inspect / extract / scan / fix）
internal/app/              MyGo 界面状态与视图
internal/service/          桌面版与 CLI 共用的检测、规划、安全与目标检查
internal/archive/          格式识别与读取适配（ZIP/TAR/GZ/RAR/7Z）
internal/encoding/         编码注册、解码、自动检测
internal/extract/          路径清洗、冲突计划、流式写入、元数据
internal/folder/           文件夹扫描、重命名计划与应用
```

## 测试

```bash
go test ./...
go tool mygo vet .
```

测试只使用代码生成、`internal/archive/testdata/` 中的小体积 fixture 或根目录 `testdata/` 下生成的 fixture，不读取用户文件。

Linux CI 会安装 `p7zip-full`、运行 `go run scripts/gen-testdata.go`，并设置 `UNMOJI_REQUIRE_FIXTURES=1`，缺少 fixture 时直接失败而不是静默跳过。CI 还会运行 `govulncheck ./...` 检查依赖中的已知漏洞。

## 本地测试数据

`testdata/` 已加入 `.gitignore`，不会提交。需要时重新生成：

```bash
go run scripts/gen-testdata.go
```

生成的 fixture：

| 文件 | 内容 |
| --- | --- |
| `gbk.zip` | GBK 文件名，ZIP 未设 UTF-8 标志 |
| `utf8.zip` | UTF-8 文件名 |
| `big5.zip` | Big5 繁体中文文件名 |
| `sjis.zip` | Shift_JIS 日文文件名 |
| `mixed.zip` | 同一 ZIP 中 UTF-8 与 GBK 混合 |
| `gbk.tar.gz` | GBK 文件名的 TAR.GZ |
| `fixture.7z` | 7Z，Unicode 文件名 |
| `encrypted.7z` | 加密 7Z，密码 `secret` |
| `encrypted-aes.zip` | AES-256 加密 ZIP，密码 `secret` |
| `encrypted-zipcrypto.zip` | ZipCrypto 加密 ZIP，密码 `secret` |
| `folder-gbk/` | 文件夹模式 fixture：GBK 文件名、子目录和普通 UTF-8 文件 |

生成 7Z 需要本机有 `7z` 命令；没有时会跳过这两个文件。

## 已知限制

- TAR.GZ 会先解压到临时文件再读取目录，超大归档会占用等量临时磁盘空间。
- RAR4 的原始文件名字节由 `rardecode` 内部解码；如果库已按错误代码页解码，Unmoji 拿不到原始字节，无法再做一次编码修复。
- 非 UTF-8 目的编码只在 Linux 上是真正的字节级写入；Windows/macOS 以 Unicode 保存文件名，主要影响旧版程序通过字节接口读取的结果。
- 7Z 分卷、TAR.XZ/ZST 尚未支持。
- ZipCrypto 没有密码校验值；错误密码通常会在解压前的验证阶段发现，超大加密文件可能要到实际解压时才报错。
- 属性保留目前覆盖修改时间、Unix 权限、符号链接；所有者/组、ACL、xattr 尚未实现。
- 文件夹模式目前只支持 Linux；Windows/macOS 的文件名在解压时已经转成 Unicode，原始字节不一定可逆。
- 文件夹模式会自动尝试 CP437、CP850、CP1252、Latin-1、CP936 反向桥接，处理 Ark 等工具产生的 Unicode 乱码；CP950、CP932、CP949 桥接尚未自动支持，这类 Unicode 乱码暂时无法在文件夹模式里还原。
- 重命名不会修改文件内容，也不会自动更新文件内部对旧文件名的引用（HTML、播放列表、符号链接目标等）。
- 文件夹模式的撤销记录只保留在本次运行内，退出应用后无法撤销。
- 超大文件夹的预览会逐项检查目标路径，首次扫描和切换编码可能需要一点时间。

## 隐私

应用完全离线运行，不发送网络请求，不收集文件名、路径或压缩包内容。
