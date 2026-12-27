# Jerformance

**让电脑在 AI 智能体工作时保持流畅。**

作者：Erdem Koçak, Weberd Agency, [weberd.net](https://weberd.net)

[English](README.md) · [Türkçe](README.tr.md) · [Français](README.fr.md) · [Español](README.es.md) · 中文

你正在使用 Photoshop，两个编程智能体同时启动了构建和浏览器测试，电脑随即失去响应。Jerformance 把所有智能体的重型命令放进同一个队列，等电脑有余力时再启动。`git status` 之类的轻量命令无需排队。

## 安装

Windows（在 PowerShell 中）：

```powershell
irm https://raw.githubusercontent.com/weberdRA/jerformance/v0.1.0-beta.1/install.ps1 | iex
```

macOS 和 Linux：

```sh
curl -fsSL https://raw.githubusercontent.com/weberdRA/jerformance/v0.1.0-beta.1/install.sh | sh
```

脚本会从本仓库的发布页面下载程序，核对 SHA-256 校验和，并配置它找到的工具，同时为 Claude Code、Codex 和 Gemini CLI 添加 `jerformance` 技能（skill）。无需管理员权限。程序尚未进行代码签名，Windows 可能会显示警告。

然后请重新启动已打开的智能体会话。**Codex 需要你批准新的 hook：** 在 Codex 中输入一次 `/hooks`。

## 使用

一切自动进行。想查看时可以运行：

```text
jerformance status        负载和容量
jerformance queue         正在运行和等待的任务及原因
jerformance profile eco   减少并行任务（balanced、performance）
jerformance doctor        检查安装
jerformance run -- npm run build
jerformance uninstall --all --purge
```

如果找不到该命令，请使用 `~/.jerformance/bin/jerformance`。

## 须知

- Claude Code 已在 Windows 的真实会话中得到验证。**其他工具目前只用示例事件测试过。**
- Jerformance 不会停止正在运行的程序，不会改动风扇、BIOS 或电源设置，也不会批准任何权限请求。
- 它无法控制云端的任务，也不能保证电脑永远不会卡死。
- 它会增加耗时：在我们的处理器密集型测试中，六个重型任务的总时间增加了一倍，而前台小任务的最大延迟从 2067 毫秒降到 4 毫秒（仅在一台笔记本电脑上测得）。详见 [docs/benchmarks.md](docs/benchmarks.md)。
- 没有遥测。命令和代码绝不会写入磁盘。

工具列表：[docs/compatibility.md](docs/compatibility.md)。完整文档：[英文 README](README.md)。许可证：[MIT](LICENSE)。
