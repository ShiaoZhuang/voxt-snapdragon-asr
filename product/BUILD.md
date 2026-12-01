# 构建和调试 Snap-Voxt

GitHub 的 `main` 和发行 ZIP 内的 `src/` 使用同一个 Voxt 桌面入口。Windows ARM64 开发机需要 Git、Python 3.11+ 和支持自动获取工具链的 Go。首次构建可能下载 Go 工具链、Go 模块和 MyGo 的 SQLite 依赖。

## 从发行 ZIP 开发

全部解压。桌面首页在 `src/desktop/home_page.go`，应用入口在 `src/desktop/main.go`。录音与快捷键助手在 `src/native/windows-helper`，ASR 服务在 `src/native/main.cpp`，应用过项目补丁的推理引擎在 `src/llama.cpp`。

退出运行中的 Snap-Voxt，在 **src** 中运行以下命令。构建脚本读取同包的运行库，把新程序写回当前应用目录。本地构建和发行版共用当前 Windows 用户的 `%APPDATA%\Snap-Voxt\models`。

```powershell
python product/build.py --out ..
```

要在 Go 调试器中给主页或听写流程设置断点，改用 `python product/build.py --out .. --debug`，然后从 ZIP 根目录运行 `dlv exec .\app\Snap-Voxt.exe`。先用普通启动器准备一次模型。调试需要支持 Windows ARM64 的 Go 调试器。

## 从 GitHub 构建

```sh
git clone https://github.com/ShiaoZhuang/voxt-snapdragon-asr.git
cd voxt-snapdragon-asr
python product/build.py
```

程序生成在 `dist/Snap-Voxt`。直接修改仓库的 `desktop/` 即可。加 `--zip` 会同时打包程序和源码。默认按 SHA-256 校验并复用发行版 ASR 服务。开发端可以用 `--runtime PATH` 指向原版 ZIP 或解压的 app 目录。

## 修改推理后端

安装 ARM64 Visual Studio C++ 工具链、Clang、CMake、Ninja。在仓库根目录或 ZIP 的 src 中执行：

```powershell
.\scripts\win-arm64\build_native.ps1 -BuildDirectory .\build\product-native -BackendOnly -Hexagon -InstallHexagonSdk -ExternalHtpOps -ProductBuild
python product/build.py --backend-dir build/product-native/hexagon/bin
```

ZIP 内的构建直接使用可编辑的 `llama.cpp/`。在 Git checkout 中首次原生构建会获取并应用锁定的引擎补丁。使用 ZIP 就地替换自编译后端时，第二条命令加 `--out ..`。构建所需的 Hexagon SDK、OpenCL 头文件和 loader 按需获取；用户端使用原厂驱动和匹配的签名 DSP 库。修改 DSP 算子需为新的库取得设备接受的签名。

主模型来自 Hugging Face，配套编码器和草稿取自本项目 Release，运行库取自 Qualcomm GenieX 签名归档。[主模型](https://huggingface.co/ggml-org/Qwen3-ASR-1.7B-GGUF/tree/36a678687ba7d07a74ca70ccb0e36902e005fb80) · [配套模型](https://github.com/ShiaoZhuang/voxt-snapdragon-asr/releases/tag/veri-1) · [Qualcomm GenieX](https://github.com/qualcomm/GenieX/releases/tag/v0.12.0)
