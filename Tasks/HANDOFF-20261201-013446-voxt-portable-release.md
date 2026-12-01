# Snap-Voxt Windows 完整桌面发布

2026-12-01 01:34:46 US/Pacific。所属任务 [Voxt 骁龙本地 ASR](TASK-20261121-voxt-snapdragon-asr.md)。此前 [HANDOFF-20261201-012242-voxt-portable-release.md](HANDOFF-20261201-012242-voxt-portable-release.md)。

正式桌面和资源准备已统一采用 Roaming 下的 Snap-Voxt 模型目录，开始最终 Windows ARM64 验收。

确认 1.5.2 探测有限个开发与已安装路径并把命中的受校验文件复制进解压目录。1.5.3 删除探测和旧覆盖；启动器、模型管理、桌面存储与后端配置共用 `%APPDATA%\Snap-Voxt\models`。新增目录迁移、擦除保护与旧路径回归。此前完整主界面、隐私、Windows Credential Manager 经 06a9c91 的 Windows ARM64 工作流验证。下一步打包并从公开 ZIP 验证安装路径。

产品工作树 main @ 06a9c916790927d2ae111205df9a3c490b10fd18。协调工作树 experiment/real-qnn-replay @ d832c7730f060740d2af47a248d41289b74fa4f6，已有本地修改保留。
