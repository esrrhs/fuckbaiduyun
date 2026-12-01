# fuckbaiduyun

[<img src="https://img.shields.io/github/license/esrrhs/fuckbaiduyun">](https://github.com/esrrhs/fuckbaiduyun)
[<img src="https://img.shields.io/github/languages/top/esrrhs/fuckbaiduyun">](https://github.com/esrrhs/fuckbaiduyun)
[<img src="https://img.shields.io/github/v/release/esrrhs/fuckbaiduyun">](https://github.com/esrrhs/fuckbaiduyun/releases)
[<img src="https://img.shields.io/github/downloads/esrrhs/fuckbaiduyun/total">](https://github.com/esrrhs/fuckbaiduyun/releases)
[<img src="https://img.shields.io/github/actions/workflow/status/esrrhs/fuckbaiduyun/go.yml?branch=master">](https://github.com/esrrhs/fuckbaiduyun/actions)

百度网盘本地加解密工具。按文件加密、保持目录结构，并可按大小自动拆分，避免上传时被和谐或触发体积限制。

界面用 Go + [Fyne](https://fyne.io/) 实现，支持 Windows、macOS、Linux（amd64 / arm64）。加密时写入带校验的新格式；以前生成的 `.fuckbaiduyun` 文件仍可解密。当前版本见 `version.go`。

## 特性

- 单文件加密，输出目录结构与输入一致，方便单独浏览、下载
- 按 1MB 块做 RC4 加密
- 可按 1G / 4G / 10G / 20G 自动拆分，也可选择不拆分
- 单线程处理，不占满系统资源
- 任务进度、当前文件进度分开显示，运行中可取消
- 记住上次的目录、密码、加密/解密和切分选项（保存在用户配置目录，权限 0600）
- 只写输出目录，不改动输入文件
- 中断后可从进度文件继续；解密遇到半成品会覆盖后重试
- 新格式带密码校验和明文哈希：错密码、缺分片或文件损坏会明确报错
- 加密完成后回读校验，确认与原文一致

## 用法

1. 打开程序
2. 选择输入目录、输出目录
3. 填写密码（密码框默认隐藏）
4. 选择切分大小（或「不拆」），以及加密或解密
5. 点击 GO，需要中途停止时点「取消」

加密结果为 `原文件名.fuckbaiduyun`，超出切分大小时继续生成 `.0`、`.1` … 分片。解密时选中加密文件所在目录即可，分片会自动拼接。

「交换」会互换输入/输出路径，并在加密、解密之间切换。

2.0.2 起新加密的文件在主体开头带有校验头（密码校验、分片数、SHA-256）。旧版客户端无法解密这些新文件；本版本可以解密 2.0.2 之前生成的旧文件（旧文件没有校验头，无法事先检测错误密码，但仍会检查分片是否有中间缺口）。

配置文件位于系统用户配置目录下的 `fuckbaiduyun/config.json`（Linux 一般为 `~/.config/fuckbaiduyun/config.json`，macOS 为 `~/Library/Application Support/fuckbaiduyun/config.json`，Windows 为 `%AppData%\fuckbaiduyun\config.json`）。若旁边还有旧版的 `.fuckbaiduyun.json`，会自动迁移并删除旧文件。

## 构建

需要 Go 1.27+ 和 C 编译器。Windows 可用 MSYS2 gcc。

```bash
# Windows：必须加 -H windowsgui，否则会弹出控制台黑框
go build -ldflags="-H windowsgui" -o fuckbaiduyun.exe .

# macOS / Linux
go build -o fuckbaiduyun .
```

```bash
# 纯逻辑测试（不依赖 Fyne / CGO）
go test ./internal/...

# 全部测试（包含 version 格式检查，需要 Fyne 的系统依赖）
go test ./...
```

## 发布

版本号写在 `version.go` 的 `Version`。把它改成一个还没发过的号（如 `2.0.2`）并推到 `master` 后，GitHub Actions 会：

1. 对比该版本是否已有 GitHub Release
2. 没有则分别在 Windows / macOS / Linux 上编译打包（含 amd64 与 arm64）
3. 自动创建 `v版本号` 的 Release 并上传各平台压缩包

同一版本号重复推送不会再发。也可在 Actions 里手动跑 `Release` 工作流。

## 下载

https://github.com/esrrhs/fuckbaiduyun/releases

## 示例

![界面](show.png)
