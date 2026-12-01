# Voxt 骁龙 Windows ARM64 本地 ASR
status: in-progress

current_handoff: [HANDOFF-20261130-235114-voxt-snapdragon-asr.md](HANDOFF-20261130-235114-voxt-snapdragon-asr.md)

## 目标与边界
保留 Voxt 交互和协议，从干净上游构建 Qwen3-ASR 1.7B + DFlash。旧骁龙原型只提供性能现象参考。
## 仓库与依据
当前独立项目根目录，分支 main。相邻 sglang-omni 仓库的 feat/dflash-profile-benchmark 分支为 Mac 基准。实施与验收以 [PLAN.md](../PLAN.md) 为准。
## 实施与验收清单
- [x] 以一个 ZIP 交付完整 Voxt 桌面和可编辑源码。
- [x] 以 Snap-Voxt 名称构建和验证正式版启动器、桌面和便携包。
- [x] 便携版与可构建的正式源码对齐 main，发布资产按 SHA-256 固定。
- [x] 确认路线、实机交接约定与验收阈值，初始化任务跟踪。
- [x] 固定源码、模型 SHA 与评测清单，重测 Mac 基准。
- [x] 导出 F16 音频塔和因果 Draft GGUF，完成 Apple CPU 与 Metal 同样本推理对照。
- [x] 实现 Voxt 离线 Final 托管协议、Target-only 与固定 DFlash，Mac Metal 31 条逐 token 等价通过。
- [x] 交付 Veri 1 本地离线包，确认原生 Windows ARM64 EXE/DLL 与模型、评测集哈希。
- [ ] 获取 Oryon/Adreno 四组 31 条实机结果，满足质量与接收门槛。
- [ ] 移植自适应投机回退，并基于骁龙结果测延迟。
- [ ] 完成 Hexagon Target 验证前向的实机可行性与性能报告。
- [ ] 验收 Windows 桌面听写与实时接口。
## Current State
Snap-Voxt 1.5.2 完整桌面与源码同包，构建和开发机回放已通过，待新包实机试录。

## 依赖与下一步
从 v1.5.2 Release 获取便携 ZIP，在 Snapdragon X Elite、Windows 11 ARM64 上验证首次资源准备、离线听写与文本回填。
