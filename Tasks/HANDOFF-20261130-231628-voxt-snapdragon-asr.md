# Snap-Voxt 1.5.1 便携版验收

所属任务 [TASK-20261121-voxt-snapdragon-asr.md](TASK-20261121-voxt-snapdragon-asr.md)。时间 2026-11-30 23:16:28 US/Pacific。

main 基线 f4146edca64f1d97c127311055b2c8f5685c6a08。本次变更涉及 README、构建指南、便携和桌面启动入口、发布脚本及任务跟踪。ZIP、入口程序与窗口标题统一使用 Snap-Voxt。根 README 说明 Windows on Arm 平台、离线隐私、HTP 推理和 Voxt 流式缓存。API 改写与纪要属于用户可选的外部工作流。

Windows ARM64 交叉构建、Go 桌面与启动器测试、ZIP 完整性和五个 ARM64 PE 检查通过。启动器按需准备模型及签名 DSP 运行库。ZIP 为 14,375,920 字节，SHA-256 为 0b8c4ed6b80d7a4df800016b31c46d77e9fbe27cda466465aec361bac5d74e29。开发机 CPU 使用 24.776 秒录音走实际桌面处理链路，10 次预览与 1 次终稿每次只计算一次整段 Mel。可用 check-trace.py 检查本地 .local/snap151/build.log，退出码 0。

下一步从 GitHub v1.5.1 下载便携包，在 Snapdragon X Elite、Windows 11 ARM64 实测本机自检、断网听写和 Caps Lock 输入。
