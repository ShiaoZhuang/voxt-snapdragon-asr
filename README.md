# Snap-Voxt

Snap-Voxt 是专为骁龙 Windows on Arm 笔记本设计的离线语音转文本应用，已在搭载 Snapdragon X Elite 的 Windows 11 ARM64 笔记本上测试。它支持日常听写、访谈和会议发言转录。模型与运行库就绪后，识别可完全断网运行，录音和转录文本留在本机，适合需要本地处理敏感内容的企业场景。

## 使用

在装有原厂 NPU 驱动的骁龙本上，将便携 ZIP 全部解压，运行 **Snap-Voxt.exe**。首次启动会复用已有模型并下载缺项，建议预留 4 GB 空间。将光标放在输入框，点按 **Caps Lock** 开始听写，再按一次结束并输入文字。[下载 Windows ARM64 版](https://github.com/ShiaoZhuang/voxt-snapdragon-asr/releases/download/v1.5.1/Snap-Voxt-1.5.1-windows-arm64.zip)

需要润色文字或生成会议纪要时，可在外部工具中将选定的转录文本交给企业自选的 LLM API。此步骤由用户发起，离线听写本身无需调用 API。

## 实现

- **前端**基于 Voxt，适配 Windows 麦克风、全局快捷键和文本输入。流式预览通过双缓存复用音频编码结果和主模型的 KV 缓存，减少预览与终稿之间的重复计算。
- **后端**采用 llama.cpp 和 ggml-hexagon。音频编码器、Qwen3-ASR 主模型和 DFlash 草稿模型的推理均配置在骁龙 HTP NPU 上。DFlash 先预测候选 token，再由主模型批量验证，实现投机解码加速。

默认分支 `main` 提供正式版源码。在仓库根目录运行 `python product/build.py` 即可编译自己的版本。[构建指南](product/BUILD.md)
