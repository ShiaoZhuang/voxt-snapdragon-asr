Snap-Voxt 1.5.1 · Snapdragon X Elite · Windows 11 ARM64

将整个 ZIP 解压到可写文件夹，双击最外层的 Snap-Voxt.exe。第一次会显示下载进度，准备模型和高通官方的 NPU 运行库。请预留 4 GB 空间。遇到中断，重新打开即可继续。若旧 Pilot 仍在运行，先退出，释放 Caps Lock。
在 Snap-Voxt 窗口点击「本机自检」。把光标放到记事本，点按 Caps Lock 开始，说完再点一次。也可以在 Snap-Voxt 窗口试录。
资源就绪后可离线使用。音频与文字在本机处理。移动便携版时复制整个文件夹；退出后删除该文件夹即可移除便携版。
若已有自定义位置的模型，可在首次启动前把 target.gguf、mmproj.gguf、draft-4.gguf 放入 app/models。首次启动会核对每个文件的 SHA-256。

源码与构建指南 https://github.com/ShiaoZhuang/voxt-snapdragon-asr
