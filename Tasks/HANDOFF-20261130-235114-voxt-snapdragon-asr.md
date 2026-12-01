# Snap-Voxt 1.5.2 完整桌面

所属任务 [TASK-20261121-voxt-snapdragon-asr.md](TASK-20261121-voxt-snapdragon-asr.md)。时间 2026-11-30 23:51:14 US/Pacific。

main 基线 3d9b71ff9bd665c28282f5c445ca1a7e6ced246b。桌面入口改为 desktop/main.go 的 Voxt 完整 shell，移除简化应用，恢复首页、历史、功能侧栏和设置。沿用 Windows 适配、Enhanced 1.5 及本地后端鉴权，Windows API 凭据使用本用户的 Credential Manager。

ZIP 内含桌面、SQLite、录音助手和本地服务，src 内含桌面工程、源码构建入口与应用过补丁的 llama.cpp/ggml。ZIP 为 44,990,615 字节，SHA-256 为 c7c331f917607a1b29013fbcf949372876fda5f4faa73b1cf91328562fdd2981。CRC、Windows 大小写路径唯一性、ARM64 PE 与源码清单通过。包内源码 CMake 配置成功。开发机上通过首页渲染、会话与历史测试。24.776 秒录音经会话链路生成终稿，各次请求只做一次整段 Mel。日志 .local/snap152/qa.log、package.log、cmake.log。重复解压校验遇到工作盘空间不足，清理本次生成的临时副本后采用逐项字节校验。

下一步用发布 ZIP 在 Windows ARM64 打开完整窗口、注册 Caps Lock 和从解包源码重建，再由骁龙实机验证麦克风与 HTP0 听写。
