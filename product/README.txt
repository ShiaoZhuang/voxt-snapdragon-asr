Snap-Voxt 1.5.3 · Windows 11 ARM64 · Snapdragon X Elite

全部解压，双击最外层的 Snap-Voxt.exe 进入主页。升级前退出正在运行的程序，解压到原目录可复用 app/models。首次使用请预留约 4 GB。缺少模型或签名 NPU 运行库时，启动器会先询问是否允许从原发布源下载。资源齐备后可断网使用。

在记事本中点按 Caps Lock 开始听写，再按一次结束。若目标输入框无法确认，请从桌面结果卡手动复制。Windows 麦克风授权可在「设置 → 隐私和安全性 → 麦克风」中检查。
转录历史默认关闭。公司可单独预设 QGenie 供主动文字改写或会议纪要使用。详细的数据流、配置和离线准备方法见 src/product/WINDOWS.md。

源码位于 src。桌面入口是 src/desktop/main.go。退出程序后，在 src 运行 python product/build.py --out .. 可运行修改后的版本。调试说明见 src/product/BUILD.md。
