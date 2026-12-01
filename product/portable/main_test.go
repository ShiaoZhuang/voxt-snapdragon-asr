package main

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func testAsset(name, content string) asset {
	return asset{Path: name, Size: int64(len(content)), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(content)))}
}
func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
func TestPrepareUsesOnlyTheCanonicalModelDirectory(t *testing.T) {
	app, modelsDir, other := t.TempDir(), t.TempDir(), t.TempDir()
	f := folders{app, modelsDir}
	t.Setenv("VOXT_PORTABLE_IMPORT", other)
	t.Setenv("VOXT_SNAPDRAGON_MODELS", other)
	model := testAsset("models/target.gguf", "target")
	dsp := testAsset("backend/example.so", "dsp")
	plan := downloads{Models: []asset{model}, DSP: []asset{dsp}}
	writeFile(t, other, model.Path, "target")
	writeFile(t, app, model.Path, "target")
	writeFile(t, app, dsp.Path, "dsp")
	if err := prepare(f, plan, func() bool { return false }); err == nil {
		t.Fatal("used a legacy model")
	}
	writeFile(t, modelsDir, "target.gguf", "target")
	if err := prepare(f, plan, rejectDownload(t)); err != nil {
		t.Fatal(err)
	}
	otherVersion := t.TempDir()
	writeFile(t, otherVersion, dsp.Path, "dsp")
	if err := prepare(folders{otherVersion, modelsDir}, plan, rejectDownload(t)); err != nil {
		t.Fatal(err)
	}
	writeFile(t, modelsDir, "target.gguf", "corrupt")
	if err := prepare(f, plan, func() bool { return false }); err == nil {
		t.Fatal("invalid canonical copy accepted")
	}
	if !matches(filepath.Join(app, model.Path), model) {
		t.Fatal("legacy model was modified")
	}
}

func TestReusePartialFromPrimaryForMirror(t *testing.T) {
	dir := t.TempDir()
	target := testAsset("target.gguf", "AAABBB")
	target.Parts = []asset{testAsset("part1", "AAA"), testAsset("part2", "BBB")}
	dest := filepath.Join(dir, target.Path)
	writeFile(t, dir, "target.gguf.part", "AAAx")
	writeFile(t, dir, "part2", "BBB")
	if err := fetchParts(dest, target); err != nil {
		t.Fatal(err)
	}
	if !matches(dest, target) {
		t.Fatal("assembled incorrect target")
	}
}
func TestRejectMismatchedDSP(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "backend"), 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "z.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	w, err := z.Create("sdk-windows-arm64/lib/llama_cpp/lib.so")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write([]byte("altered")); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	so := testAsset("backend/lib.so", "pinned")
	if err = extractDSP(path, dir, []asset{so}); err == nil {
		t.Fatal("accepted a different library")
	}
	if _, err = os.Stat(filepath.Join(dir, so.Path)); !os.IsNotExist(err) {
		t.Fatal("published an unverified DSP library")
	}
}

func rejectDownload(t *testing.T) func() bool {
	t.Helper()
	return func() bool { t.Fatal("download requested when verified local assets were available"); return false }
}

func TestPreparationWaitsForConsent(t *testing.T) {
	dir := t.TempDir()
	a := testAsset("models/target.gguf", "audio")
	a.URL = "https://invalid.example"
	calls := 0
	modelsDir := t.TempDir()
	err := prepare(folders{dir, modelsDir}, downloads{Models: []asset{a}}, func() bool { calls++; return false })
	if err == nil || calls != 1 {
		t.Fatalf("err=%v requests for consent=%d", err, calls)
	}
	if _, err := os.Stat(filepath.Join(modelsDir, "target.gguf.part")); !os.IsNotExist(err) {
		t.Fatal("download started without consent")
	}
}
