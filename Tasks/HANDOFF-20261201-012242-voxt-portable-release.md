# Snap-Voxt Windows 完整桌面发布

2026-12-01 01:22:42 US/Pacific。所属任务 [Voxt 骁龙本地 ASR](TASK-20261121-voxt-snapdragon-asr.md)。此前 [HANDOFF-20261201-010618-voxt-portable-release.md](HANDOFF-20261201-010618-voxt-portable-release.md)。

v1.5.3 Windows 完整桌面、隐私和离线行为回归通过，正在验证用户凭据的重开和删除流程。

Windows 11 ARM64 运行 46615137625（job 142530144302，success），源码 f0f33fb9。在实际 ZIP 打开主窗口，SQLite 加载，注册 Caps Lock；冷启动 12 秒的进程级 Windows Filtering Platform 审计通过，独立 curl 请求证明审计已生效。用解压的源码重新编译调试桌面、helper、启动器。模型/麦克风/快捷键/通用/音频、关于与外部链接、隐私、词典和服务配置视图通过渲染测试。跑过旧设置迁移，取消/失败无 WAV、手工别名、会议显式保存/丢弃/崩溃恢复、凭据增改删、本地 TLS 公司接口及跳转拒绝、中文翻译一致性、ASR 回环和目标应用保护。先前运行 46614241128 的测试文件 Windows 路径分隔符、Unix 进程检查已修复。
下一步用相同的 Windows 流程验证 Test → Save → 关闭并重新打开同一个数据目录 → 调用模拟公司服务 → 删除并确认凭据失效。通过后将同一产物随 main/tag 发布。X Elite 麦克风和真实公司服务仍需分别验证。

产品工作树 main @ f0f33fb9f682dc64e9b47547001a6f65084943e6。协调工作树 experiment/real-qnn-replay @ d832c7730f060740d2af47a248d41289b74fa4f6，已有本地修改保留。
