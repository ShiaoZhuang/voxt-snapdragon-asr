package main

import (
	"os"
	"path/filepath"

	"voxt/portable/paths"
)

func allowWindowsExternalURL(url string) bool { return url == "ms-settings:privacy-microphone" }

// Binaries travel with the desktop. The model weights stay in the user's
// roaming application data, including when the executable is relocated.
func useSnapdragonProfile(root string) error {
	dir, err := paths.Models()
	if err != nil {
		return err
	}
	for _, key := range []string{"VOXT_QNN_VERIFY_DIR", "VOXT_QNN_VERIFY_PORT", "VOXT_QNN_VERIFY_TOKEN", "VOXT_EXPERIMENTAL_ENCODER_CACHE", "VOXT_EXPERIMENTAL_TARGET_KV", "VOXT_PROFILE_ENCODER_CACHE", "VOXT_VERIFY_CAPTURE_DIR", "VOXT_VERIFY_CAPTURE_ALL_LAYERS", "VOXT_TRACE_INTERDEVICE_COPY", "LLAMA_DFLASH_DEV", "GGML_HEXAGON_OPFILTER", "GGML_HEXAGON_OPTRACE"} {
		os.Unsetenv(key)
	}
	backend := filepath.Join(root, "backend")
	for key, value := range map[string]string{
		"MYGO_SQLITE_LIBRARY":    filepath.Join(root, "mygo-sqlite3.dll"),
		"VOXTNEW_OMNI_RUNTIME":   filepath.Join(backend, "qwen3_asr_server.exe"),
		"VOXTNEW_HELPER":         filepath.Join(root, "voxtnew-helper.exe"),
		"VOXT_SNAPDRAGON_MODELS": dir,
		"VOXTNEW_DRAFT_BITS":     "4", "VOXT_ASR_BACKEND": "hexagon", "VOXT_AUDIO_BACKEND": "hexagon", "VOXT_DRAFT_BACKEND": "hexagon",
		"GGML_HEXAGON_LIBHTP_DIR": backend, "GGML_HEXAGON_DEVICES": "HTP0", "GGML_HEXAGON_OPBATCH": "2048", "GGML_HEXAGON_OPQUEUE": "8",
		"GGML_HEXAGON_OPFUSION": "1", "GGML_HEXAGON_OPPOLL": "0", "GGML_HEXAGON_VERBOSE": "0", "GGML_HEXAGON_PROFILE": "0",
		"LLAMA_ARG_BATCH": "2048", "LLAMA_ARG_UBATCH": "512", "LLAMA_ARG_LOG_VERBOSITY": "3",
		"VOXT_AUDIO_CONV_LAYOUT": "0", "VOXT_AUDIO_POS_BROADCAST": "0", "VOXT_ASR_TRACE": "0",
	} {
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}
	return nil
}
