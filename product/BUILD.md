# 从源码构建 Snap-Voxt

先安装 Git、Python 3.11+、tar 和支持自动获取工具链的 Go。默认构建会编译便携启动器、Windows 桌面及录音助手，并从发布包复用已校验的原生后端。

```sh
git clone https://github.com/ShiaoZhuang/voxt-snapdragon-asr.git
cd voxt-snapdragon-asr
python product/build.py
```

产物在 `dist/Snap-Voxt`，启动入口为 `Snap-Voxt.exe`。添加 `--zip` 可生成便携 ZIP。以下步骤用于修改 llama.cpp、音频处理或 HTP 主机端代码。

## Windows ARM64

准备 ARM64 Visual Studio C++ 工具链、Clang、Git、Python 3.11+、CMake、Ninja 和 Go。从仓库根目录的开发者 PowerShell 运行以下命令。构建脚本从来源锁获取固定的 llama.cpp、OpenCL 和 Hexagon SDK，应用本仓库的补丁，启用本地回环鉴权。外部 HTP 库沿用便携启动器获取的官方 v73 签名库。

```powershell
.\scripts\win-arm64\build_native.ps1 -BuildDirectory .\build\product-native -BackendOnly -Hexagon -InstallHexagonSdk -ExternalHtpOps -ProductBuild
python product/build.py --backend-dir build/product-native/hexagon/bin --zip
```

完整 Hexagon SDK 用于构建，用户端只需要 OEM 驱动和匹配的 DSP 库。修改 DSP 算子本身时，编译出的新库需要与它匹配的设备可接受签名。

## 运行时资源

便携启动器从 Hugging Face 获取 Qwen3-ASR 1.7B Q8 主模型，复用本仓库发布的 F16 音频编码器和 Q4 草稿模型，并从 Qualcomm 官方归档提取 v73 DSP 库与签名目录。自备资源可通过 `VOXT_PORTABLE_IMPORT` 指定旧目录，启动器按 SHA-256 校验。[主模型](https://huggingface.co/ggml-org/Qwen3-ASR-1.7B-GGUF/tree/36a678687ba7d07a74ca70ccb0e36902e005fb80) · [配套模型](https://github.com/ShiaoZhuang/voxt-snapdragon-asr/releases/tag/veri-1) · [Qualcomm GenieX](https://github.com/qualcomm/GenieX/releases/tag/v0.12.0)

## 已有工作区

已有锁定提交的上游 Git checkout 可以传 `--upstream PATH`；已有原版便携 ZIP 或其中的 app 目录可以传 `--runtime PATH`。这些参数也适用于 macOS 交叉编译 Windows ARM64 桌面和启动器。默认只把程序和许可打进 ZIP，开发机上的模型、下载缓存、录音和日志均排除。要复现某个已发布版本，先 checkout 其版本标签。
