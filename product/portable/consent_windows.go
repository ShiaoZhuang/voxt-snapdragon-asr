package main

import (
	"syscall"
	"unsafe"
)

// Ask once per preparation, after local reuse and before starting curl.
func confirmAssetDownload() bool {
	title, _ := syscall.UTF16PtrFromString("Snap-Voxt")
	msg, _ := syscall.UTF16PtrFromString("缺少已验证的本地模型或 NPU 运行库。是否从 Hugging Face 和 GitHub 下载？离线部署请将三个 GGUF 放在 %APPDATA%\\Snap-Voxt\\models，签名库放在 app\\backend。\n\nDownload missing models or runtime files from Hugging Face and GitHub? Choose No to supply the files offline.")
	const yesNoQuestionDefaultNo = 0x04 | 0x20 | 0x100
	result, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), yesNoQuestionDefaultNo)
	return result == 6
}
