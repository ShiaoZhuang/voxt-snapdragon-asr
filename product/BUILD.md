# 构建 Voxt 推理后端

普通桌面改动运行 `python product/build.py` 即可。以下步骤供需要修改 llama.cpp、音频处理或 HTP 主机端代码的开发者使用。

## Windows ARM64

准备 ARM64 Visual Studio C++ 工具链、Clang、Git、Python 3.11+、CMake、Ninja 和 Go。从仓库根目录的开发者 PowerShell 运行以下命令。构建脚本从来源锁获取固定的 llama.cpp、OpenCL 和 Hexagon SDK，应用本仓库的补丁，启用本地回环鉴权。外部 HTP 库沿用便携启动器获取的官方 v73 签名库。

```powershell
.\scripts\win-arm64\build_native.ps1 -BuildDirectory .\build\product-native -BackendOnly -Hexagon -InstallHexagonSdk -ExternalHtpOps -ProductBuild
python product/build.py --backend-dir build/product-native/hexagon/bin --zip
```

完整 Hexagon SDK 用于构建，用户端只需要 OEM 驱动和匹配的 DSP 库。修改 DSP 算子本身时，编译出的新库需要与它匹配的设备可接受签名。

## 已有工作区

已有锁定提交的上游 Git checkout 可以传 `--upstream PATH`；已有原版便携 ZIP 或其中的 app 目录可以传 `--runtime PATH`。这些参数也适用于 macOS 交叉编译 Windows ARM64 桌面和启动器。默认只把程序和许可打进 ZIP，开发机上的模型、下载缓存、录音和日志均排除。要复现某个已发布版本，先 checkout 其版本标签。
