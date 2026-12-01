# Snap-Voxt

Snap-Voxt 是为骁龙 Windows on Arm 笔记本适配的离线语音转文本应用，测试平台为 Windows 11 ARM64、Snapdragon X Elite。模型就绪后，录音、流式预览和最终听写均可断网完成。音频编码器、Qwen3-ASR 1.7B 主模型与 DFlash 草稿模型均在骁龙 HTP NPU 上推理。

## 使用

下载 Windows ARM64 ZIP，全部解压，双击最外层的 **Snap-Voxt.exe** 进入完整主页。首次使用请预留约 4 GB。模型固定在 `%APPDATA%\Snap-Voxt\models`，可从「设置 → 存储 → 模型文件夹」打开。缺文件时启动器会询问是否下载。升级前退出旧程序。[下载发行版](https://github.com/ShiaoZhuang/voxt-snapdragon-asr/releases/latest)

点按 **Caps Lock** 开始听写，再按一次结束。在记事本等可识别的文本框中可直接输入，其他窗口可从结果卡复制。默认关闭转录历史和录音留存。手工词典保存在本机。企业可预设 QGenie，让用户主动调用公司 API 对文字进行改写或生成会议纪要。[Windows 功能与数据说明](product/WINDOWS.md)

## 实现与开发

完整桌面基于 Voxt，适配 Windows 麦克风、全局快捷键、输入和凭据存储。流式预览复用音频编码结果和主模型 KV 缓存，每次预览使用一次整段 Mel 计算。后端采用 llama.cpp、ggml-hexagon 和 DFlash 投机解码。

正式版源码在 `main`。同一个 ZIP 包含可运行程序、可编辑的桌面与后端源码及构建脚本。[构建与调试](product/BUILD.md)
