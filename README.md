<h1>
  <picture>
    <source media="(max-width: 640px)" srcset="assets/readme/cover-mobile.png">
    <img src="assets/readme/cover.png" width="100%" alt="selgo 桌面中英查译。选中《哈姆雷特》引句中的 wit，圆角词卡在原文旁显示「机智、风趣」等释义。近义词 wisdom 处于悬停状态，演示点击近义词可继续查词。">
  </picture>
</h1>


<p align="center">
  <a href="https://github.com/lliei0x/selgo/releases"><img src="https://img.shields.io/github/v/release/lliei0x/selgo?include_prereleases&amp;display_name=tag&amp;label=%E4%B8%8B%E8%BD%BD&amp;labelColor=324B3F&amp;color=396954&amp;style=flat-square" alt="下载 GitHub 最新公开版本"></a>
  <img src="https://img.shields.io/badge/平台-Windows%2011%20%2F%20macOS%2015%2B-526759?labelColor=324B3F&amp;style=flat-square" alt="支持 Windows 11 和 macOS 15 或更新版本">
  <a href="https://github.com/lliei0x/selgo/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/lliei0x/selgo/ci.yml?branch=main&amp;event=push&amp;label=CI&amp;labelColor=324B3F&amp;style=flat-square" alt="main 分支的持续集成状态"></a>
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-526759?labelColor=324B3F&amp;style=flat-square" alt="MIT 许可"></a>
</p>

**selgo 是一款轻量的桌面中英查译工具。选中单词查释义，选中长句看译文，也可以直接输入或粘贴文字翻译。**

- 📦 **体积小。** 应用下载包约 **4–6 MiB**，提供解压即用的便携版。
- 💾 **内存占用低。** 实色性能构建的两轮空闲实测中，私有工作集 P95 为 **14.1–16.5 MiB**，取自预热空闲和最终空闲阶段。
- 🍃 **轻量干净。** Go 写的原生界面无需 WebView，查译无需账号或 API Key，本地只保存偏好和快捷键。
- 📌 **查译不打扰。** 平时待在托盘里，点击划词图标或按快捷键才查译。结果在原文旁展开，默认不抢焦点，按 `Esc` 即可收起。
- 🎨 **按自己的习惯阅读。** 六种主题可选，字号和字体也能调整。

## 下载与安装

下载 [RELEASES](https://github.com/lliei0x/selgo/releases) 版本。安装或运行前，将文件的 SHA-256 与同版本 `SHA256SUMS.txt` 中对应文件名的值核对。校验值不符、来源不明，或系统报告文件损坏、检测到恶意软件时，请勿安装或运行。

- **Windows 11** 提供安装包和便携 ZIP。Windows 下载包未签名，SmartScreen 可能提示“Windows 已保护你的电脑”。如果提示仅涉及无法识别的应用，并且你已经核对来源和校验值，可以点“更多信息”查看详情，再决定是否“仍要运行”。组织策略禁止运行时，请联系管理员。
- **macOS** 的安装包使用临时签名（ad-hoc），尚无 Developer ID 签名和 Apple 公证。将 selgo 拖入“应用程序”并尝试打开一次。若系统提示无法验证开发者或无法检查恶意软件，先关闭提示。确认来源和校验值后，可到“系统设置 → 隐私与安全性 → 安全性”找到 selgo，选择“仍要打开”，再按提示确认。该选项通常在首次尝试打开受阻后出现。

## 从源码启动

安装 [Go](https://go.dev/dl/) 1.27.3+，然后在仓库根目录运行。

```sh
go tool mygo dev     # run in development
go tool mygo build   # package into build/
go test ./internal/...
```

## 隐私与许可

主动划词查译或使用输入翻译时，文本会发给对应服务。selgo 不会在后台读取剪贴板或模拟复制。发音、复制与粘贴都由你触发，关闭查译窗即清空该会话的缓存。

源码采用 [MIT](./LICENSE) 许可。翻译服务及返回内容的授权另行适用，公开分发前须核实相应条件。
