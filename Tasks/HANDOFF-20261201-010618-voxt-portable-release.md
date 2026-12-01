# Snap-Voxt Windows 完整桌面发布

2026-12-01 01:06:18 US/Pacific。所属任务 [Voxt 骁龙本地 ASR](TASK-20261121-voxt-snapdragon-asr.md)。此前 [HANDOFF-20261130-235114-voxt-snapdragon-asr.md](HANDOFF-20261130-235114-voxt-snapdragon-asr.md)。

v1.5.3 完整 Windows 桌面候选进入验收，现行发布为 v1.5.2。

用户确认 v1.5.2 显示了真正的 Voxt 首页，同时指出模型、隐私、权限、远程服务等仍沿用通用 Mac 产品。已在完整桌面的设置、数据路径和服务层移植离线约束，用户继续通过同一正式 ZIP 获取源码和程序。未改动已冻结 ASR 推理路线。更改位于 desktop、native/windows-helper、product 和 Windows 发布验证流程。
Mac 的托管 QGenie 设置和 TLS 传输测试已过。开发盘剩余空间不足以可靠地运行整套桌面构建，下一步在 GitHub Windows 11 ARM64 从候选提交打包，打开真实主窗口并检查网络、凭据、设置和 ZIP 源码构建。公司真实服务、本地硬件音频仍待实机验收。

产品工作树 main @ 5e0af14354d29a1e90279001951327962be4350b。协调工作树 experiment/real-qnn-replay @ d832c7730f060740d2af47a248d41289b74fa4f6，已有本地修改保留。
