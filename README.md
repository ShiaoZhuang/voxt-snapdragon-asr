# Voxt

在 Snapdragon X Elite 的 Windows 11 ARM64 笔记本上本地听写。点按 **Caps Lock** 开始录音，再点一次结束，文字写入当前输入框。当前版本为 **1.5.0**。

## 下载使用

1. 从 [GitHub Release 下载 Voxt 的便携 ZIP](https://github.com/ShiaoZhuang/voxt-snapdragon-asr/releases/download/v1.5.0/Voxt-1.5.0-windows-arm64.zip)，在 Windows 资源管理器中选择「全部解压」。
2. 双击解压目录最外层的 **Voxt.exe**。首次启动检查已有文件，补齐本地听写所需的模型和运行库。建议预留 4 GB。下载中断可重新打开继续。
3. 点「本机自检」，然后在记事本里试一次 Caps Lock 听写。若已有 Pilot 在运行，先退出旧程序。

应用随文件夹移动。完成首次准备后可断网使用。需要笔记本已有 OEM NPU 驱动。麦克风音频和转写文字由本机处理。

## 首次下载的内容

| 组件 | 首次来源 | 本地用途 |
|---|---|---|
| Qwen3-ASR 1.7B Q8_0，2.165 GB | [Hugging Face 固定版本](https://huggingface.co/ggml-org/Qwen3-ASR-1.7B-GGUF/tree/36a678687ba7d07a74ca70ccb0e36902e005fb80) | 主模型。若原址失败，启动器可从本仓库 Veri 1 的等价分片恢复。 |
| F16 音频编码器，642 MB；Q4 DFlash 草稿，236 MB | [本项目已发布的 GGUF](https://github.com/ShiaoZhuang/voxt-snapdragon-asr/releases/tag/veri-1) | 编码音频及加速文本生成。上游编码器是 BF16，草稿发布源是 safetensors，这里直接使用已验证的转换产物。 |
| v73 DSP 库及签名目录 | [Qualcomm GenieX v0.12.0](https://github.com/qualcomm/GenieX/releases/tag/v0.12.0) | 从约 96 MB 的官方 ZIP 取出 libggml-htp-v73.so 和 libggml-htp.cat。准备完成后移除临时归档。 |

首次准备会检查项目已知的旧安装路径，找到与发布 SHA-256 匹配的文件就复用。其他位置可以从旧目录复制模型到 app/models，或设置 VOXT_PORTABLE_IMPORT 指向原目录后启动。每次预览和终稿沿用 1.5 的 Enhanced 调度、音频编码和 Target KV 双缓存，以及单次整段频谱计算。

## 修改与构建

直接 clone 默认的 **main** 即可取得正式产品源码，也可以 fork 后修改、编译自己的版本。发布标签（如 v1.5.0）固定对应版本。新功能在 feature/* 开发，加速对照在 experiment/* 开发，经验证的改动才合入 main。

开发端需要 Git、Python 3.11+、Go（支持自动获取上游 go.mod 锁定的工具链）和 tar。Windows 上使用原生 ARM64 开发工具。在仓库根目录运行：

```sh
git clone https://github.com/ShiaoZhuang/voxt-snapdragon-asr.git
cd voxt-snapdragon-asr
python product/build.py
```

产物在 **dist/Voxt**。启动器、桌面和录音助手从源码编译。构建脚本获取固定的上游 Voxt 源码，并从发布包复用校验过的推理后端与运行时文件。修改 [桌面入口](product/desktop/main.go)、[快捷键和麦克风](native/windows-helper) 或 [便携启动器](product/portable) 后重新执行同一命令即可。加 `--zip` 可以生成自己的便携发行包。

修改推理后端时，使用 [原生后端构建指南](product/BUILD.md) 编译自己的 llama.cpp 服务，再通过 `--backend-dir` 放入便携包。音频与生成代码位于 [native](native)，固定的上游版本和源码补丁分别在 [sources.lock.json](sources.lock.json) 与 [patches](patches)。第三方组件沿用各自许可，发行包的 app/licenses 包含所用组件的声明。
