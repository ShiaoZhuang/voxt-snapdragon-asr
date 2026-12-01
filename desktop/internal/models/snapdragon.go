package models

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"voxt/portable/paths"
)

var errPackageManaged = errors.New("the local speech model is managed by the Snap-Voxt launcher")

// Keep the UI and the runtime on the same stable IDs. The projector is part
// of the target; the draft is an attached component, not another ASR choice.
var snapdragonCatalog = []Model{
	{ID: ASRAccurate, Name: "Qwen3-ASR 1.7B (Q8_0)", Kind: ASR, Family: "qwen3-asr", Quant: "Q8_0", Runtime: Omni, Draft: ASRAccurateDraft, Default: true, Bytes: 2165034944 + 641773920},
	{ID: ASRAccurateDraft, Name: "DFlash (Q4_0)", Kind: Draft, Quant: "Q4_0", Runtime: Omni, Bytes: 235695328},
}

func packagedProfile() bool {
	return runtime.GOOS == "windows" || os.Getenv("VOXT_SNAPDRAGON_MODELS") != ""
}

func packageLocation() (string, bool) {
	if !packagedProfile() {
		return "", false
	}
	// main reports a missing application data directory at startup. A manager
	// opened independently still stays package-only with no usable directory.
	dir, _ := paths.Models()
	return dir, true
}

var packagedFiles = [...]string{"target.gguf", "mmproj.gguf", "draft-4.gguf"}

func productCatalog() []Model {
	if packagedProfile() {
		return snapdragonCatalog
	}
	return catalog
}

func completePackage(dir string) bool {
	if !filepath.IsAbs(dir) {
		return false
	}
	for _, name := range packagedFiles {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return false
		}
	}
	return true
}

func (m *Manager) Packaged(id string) bool {
	return m.packageOnly && (id == ASRAccurate || id == ASRAccurateDraft)
}

// packagedBytes measures files already on disk, including an incomplete bundle.
func packagedBytes(dir string) (int64, error) {
	if !filepath.IsAbs(dir) {
		return 0, nil
	}
	var bytes int64
	for _, name := range packagedFiles {
		info, err := os.Stat(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return 0, err
		}
		if info.Mode().IsRegular() {
			bytes += info.Size()
		}
	}
	return bytes, nil
}
