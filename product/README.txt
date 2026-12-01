Snap-Voxt 1.5.2 · Windows 11 ARM64 · Snapdragon X Elite

全部解压并打开最外层的 Snap-Voxt.exe。首次启动会准备模型和 Qualcomm 签名的 NPU 运行库，请预留 4 GB。资源就绪后可断网听写。
升级前从旧 Voxt 的托盘菜单退出，然后把 ZIP 内容解压到已有的程序目录，保留 app/models。首次进入可能显示欢迎向导，完成或跳过后即可进入首页。点按 Caps Lock 开始听写，再点一次结束。
首页、历史、转录、改写、会议与设置均在原版 Voxt 桌面内。LLM 功能需在设置里配置服务。公司会议的本地麦克风与 Windows 系统声音是不同的音频来源。
源码位于 src，桌面入口是 src/desktop/main.go。安装构建工具后，退出程序，在 src 中运行 python product/build.py --out ..，再打开原启动器即可运行修改版。调试请见 src/product/BUILD.md。
