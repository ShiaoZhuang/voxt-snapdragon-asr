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
func TestPrepareImportThenOfflineAndRepair(t *testing.T) {
	dir, prev := t.TempDir(), t.TempDir()
	model := testAsset("models/target.gguf", "target")
	model.URL = "https://unused.invalid"
	dsp := testAsset("backend/example.so", "dsp")
	plan := downloads{Models: []asset{model}, DSP: []asset{dsp}}
	writeFile(t, prev, model.Path, "target")
	writeFile(t, prev, "ops/example.so", "dsp")
	if err := prepare(dir, plan, []string{prev}, rejectDownload(t)); err != nil {
		t.Fatal(err)
	}
	if err := prepare(dir, plan, nil, rejectDownload(t)); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, model.Path, "changed value")
	if err := prepare(dir, plan, []string{prev}, rejectDownload(t)); err != nil {
		t.Fatal(err)
	}
	if !matches(filepath.Join(dir, model.Path), model) {
		t.Fatal("model was not repaired")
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
	err := prepare(dir, downloads{Models: []asset{a}}, nil, func() bool { calls++; return false })
	if err == nil || calls != 1 {
		t.Fatalf("err=%v requests for consent=%d", err, calls)
	}
	if _, err := os.Stat(filepath.Join(dir, a.Path+".part")); !os.IsNotExist(err) {
		t.Fatal("download started without consent")
	}
}
