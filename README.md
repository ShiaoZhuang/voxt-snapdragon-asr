# Snap-Voxt

Snap-Voxt 为骁龙 Windows on Arm 笔记本提供本地语音转文本，测试平台为 Snapdragon X Elite、Windows 11 ARM64。模型准备好后，日常听写和麦克风语音转录可完全断网运行，适合需要本地处理敏感录音的个人和企业。

## 使用

下载 ZIP 并全部解压，运行 **Snap-Voxt.exe**。首次使用需要原厂 NPU 驱动和约 4 GB 可用空间。完成欢迎向导后，在 Voxt 主页和侧栏进入历史、转录、改写、会议或设置。点按 **Caps Lock** 开始听写，再按一次将文字输入当前输入框。[下载 Windows ARM64 版](https://github.com/ShiaoZhuang/voxt-snapdragon-asr/releases/download/v1.5.2/Snap-Voxt-1.5.2-windows-arm64.zip)

听写默认在本机完成。需要润色或生成会议纪要时，可在设置中配置 LLM 服务；启用后，相应内容会发送给所选服务。

## 实现与开发

前端基于 Voxt，适配 Windows 麦克风、全局快捷键和文本输入。流式预览复用音频编码结果和主模型 KV 缓存。后端使用 llama.cpp 和 ggml-hexagon，音频编码器、Qwen3-ASR 主模型和 DFlash 草稿模型均使用骁龙 HTP NPU。DFlash 通过投机解码加速生成。

默认分支 `main` 提供正式版源码。发行 ZIP 同时包含可运行程序和 `src/` 源码，可直接修改、重新编译和调试。[构建指南](product/BUILD.md)
