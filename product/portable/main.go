package main

import (
	"archive/zip"
	"bufio"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

//go:embed downloads.json
var sources []byte

type asset struct {
	Parts             []asset
	Path, URL, SHA256 string
	Size              int64
}
type downloads struct {
	Models, DSP []asset
	Archive     asset
}

func matches(path string, a asset) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() != a.Size {
		return false
	}
	h := sha256.New()
	_, err = io.Copy(h, f)
	return err == nil && fmt.Sprintf("%x", h.Sum(nil)) == a.SHA256
}

// The downloader only appends to its own partial. A complete file is published
// after the pinned digest matches. A stopped transfer can resume on next launch.
func fetch(dest string, a asset) error {
	if matches(dest, a) {
		return nil
	}
	part := dest + ".part"
	fmt.Printf("Downloading %s (%.1f MB)\n", a.Path, float64(a.Size)/1e6)
	tool := "curl"
	args := []string{"--fail", "--location", "--proto", "=https", "--proto-redir", "=https", "--connect-timeout", "20", "--speed-time", "45", "--speed-limit", "1024", "--max-time", "3600", "--progress-bar", "--show-error"}
	if runtime.GOOS == "windows" {
		tool = filepath.Join(os.Getenv("SystemRoot"), "System32", "curl.exe")
		args = append(args, "--ssl-revoke-best-effort")
	}
	for attempt := 0; attempt < 2; attempt++ {
		s, err := os.Stat(part)
		if err == nil && s.Size() >= a.Size {
			if matches(part, a) {
				return os.Rename(part, dest)
			}
			if err := os.Remove(part); err != nil {
				return err
			}
		}
		cmd := exec.Command(tool, append(args, "--continue-at", "-", "--output", part, a.URL)...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) && exit.ExitCode() == 33 && attempt == 0 && s != nil && s.Size() > 0 {
				if err = os.Remove(part); err != nil {
					return err
				}
				continue
			}
			return fmt.Errorf("download %s: %w; rerun to resume", a.Path, err)
		}
		if matches(part, a) {
			return os.Rename(part, dest)
		}
		if err := os.Remove(part); err != nil {
			return err
		}
		if attempt == 1 {
			return fmt.Errorf("SHA-256 mismatch: %s", a.Path)
		}
	}
	return fmt.Errorf("incomplete download: %s", a.Path)
}

// Continue in the same partial file. Each complete prefix part is checked
// before reusing it, including bytes obtained from Hugging Face.
func fetchParts(dest string, a asset) error {
	partPath := dest + ".part"
	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	err = appendParts(f, dest, a.Parts)
	closeErr := f.Close()
	if err = errors.Join(err, closeErr); err != nil {
		return err
	}
	if !matches(partPath, a) {
		return fmt.Errorf("assembled %s failed SHA-256", a.Path)
	}
	return os.Rename(partPath, dest)
}

func appendParts(out *os.File, dest string, parts []asset) error {
	var pos int64
	for _, piece := range parts {
		h := sha256.New()
		n, err := io.Copy(h, io.NewSectionReader(out, pos, piece.Size))
		if err != nil {
			return err
		}
		if n == piece.Size && fmt.Sprintf("%x", h.Sum(nil)) == piece.SHA256 {
			pos += n
			continue
		}
		if err := out.Truncate(pos); err != nil {
			return err
		}
		if _, err := out.Seek(pos, io.SeekStart); err != nil {
			return err
		}
		path := filepath.Join(filepath.Dir(dest), piece.Path)
		if err := fetch(path, piece); err != nil {
			return err
		}
		source, err := os.Open(path)
		if err != nil {
			return err
		}
		n, err = io.Copy(out, source)
		source.Close()
		if err != nil {
			return err
		}
		if n != piece.Size {
			return fmt.Errorf("short part %s", piece.Path)
		}
		pos += n
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	return out.Truncate(pos)
}

func copyFrom(r io.Reader, dest string, a asset) error {
	f, err := os.CreateTemp(filepath.Dir(dest), ".voxt-copy-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(f, h), io.LimitReader(r, a.Size+1))
	closeErr := f.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return err
	}
	if n != a.Size || fmt.Sprintf("%x", h.Sum(nil)) != a.SHA256 {
		return fmt.Errorf("invalid asset %s", a.Path)
	}
	return os.Rename(f.Name(), dest)
}

func imports() []string {
	var roots []string
	if dir := os.Getenv("VOXT_PORTABLE_IMPORT"); dir != "" {
		roots = append(roots, dir)
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		enterprise, _ := filepath.Glob(filepath.Join(local, "VoxtEnterprise", "versions", "rc*-*"))
		roots = append(roots, enterprise...)
		roots = append(roots, filepath.Join(local, "GenieX CLI", "llama_cpp"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		repo := filepath.Join(home, "Documents", "voxt-snapdragon-asr")
		roots = append(roots, filepath.Join(repo, "dist", "voxt-snapdragon-veri-1"), filepath.Join(repo, ".local", "voxt-user-test", "voxt-snapdragon-user-test-1-5"))
	}
	return roots
}

func reuse(dest string, a asset, roots []string) (bool, error) {
	if matches(dest, a) {
		return true, nil
	}
	for _, root := range roots {
		for _, name := range []string{a.Path, filepath.Base(a.Path), filepath.Join("ops", filepath.Base(a.Path))} {
			src := filepath.Join(root, name)
			if !matches(src, a) {
				continue
			}
			fmt.Println("Reusing", src)
			f, err := os.Open(src)
			if err != nil {
				return false, err
			}
			err = copyFrom(f, dest, a)
			f.Close()
			return err == nil, err
		}
	}
	return false, nil
}

func extractDSP(archive, dir string, needed []asset) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, a := range needed {
		name := "sdk-windows-arm64/lib/llama_cpp/" + filepath.Base(a.Path)
		f, err := z.Open(name)
		if err != nil {
			return err
		}
		err = copyFrom(f, filepath.Join(dir, a.Path), a)
		f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

type stamp struct {
	Size, Mtime int64
	Digest      string
}

func snapshot(dir string, assets []asset) map[string]stamp {
	stamps := map[string]stamp{}
	for _, a := range assets {
		s, err := os.Stat(filepath.Join(dir, a.Path))
		if err != nil || !s.Mode().IsRegular() || s.Size() != a.Size {
			return nil
		}
		stamps[a.Path] = stamp{s.Size(), s.ModTime().UnixNano(), a.SHA256}
	}
	return stamps
}

func prepare(dir string, plan downloads, roots []string, allowDownload func() bool) error {
	lock, err := lockFolder(filepath.Join(dir, ".prepare.lock"))
	if err != nil {
		return fmt.Errorf("cannot prepare this folder (another copy may be preparing it): %w", err)
	}
	defer lock.Close()
	all := append(append([]asset{}, plan.Models...), plan.DSP...)
	stampPath := filepath.Join(dir, ".prepared.json")
	current := snapshot(dir, all)
	if raw, err := os.ReadFile(stampPath); err == nil && current != nil {
		var saved map[string]stamp
		if json.Unmarshal(raw, &saved) == nil && maps.Equal(current, saved) {
			return nil
		}
	}
	var missing []asset
	for _, a := range all {
		dest := filepath.Join(dir, a.Path)
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		ok, err := reuse(dest, a, roots)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		missing = append(missing, a)
	}
	if len(missing) > 0 && !allowDownload() {
		return errors.New("local assets are missing or damaged; supply the original files offline or approve the download / 缺少本地资源，请离线补齐或允许下载")
	}
	var needed []asset
	for _, a := range missing {
		dest := filepath.Join(dir, a.Path)
		if a.URL != "" {
			if err := fetch(dest, a); err != nil {
				if len(a.Parts) == 0 {
					return err
				}
				fmt.Println("Hugging Face download failed; trying the matching GitHub Release parts:", err)
				if alternative := fetchParts(dest, a); alternative != nil {
					return errors.Join(err, alternative)
				}
			}
		} else {
			needed = append(needed, a)
		}
	}
	if len(needed) > 0 {
		file := filepath.Join(dir, plan.Archive.Path)
		if err := fetch(file, plan.Archive); err != nil {
			return err
		}
		if err := extractDSP(file, dir, needed); err != nil {
			return err
		}
		if err := os.Remove(file); err != nil {
			return err
		}
	}
	stamps := snapshot(dir, all)
	if stamps == nil {
		return errors.New("missing portable assets after preparation")
	}
	raw, err := json.Marshal(stamps)
	if err != nil {
		return err
	}
	return os.WriteFile(stampPath, raw, 0600)
}
func run() error {
	var plan downloads
	if err := json.Unmarshal(sources, &plan); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Join(filepath.Dir(exe), "app")
	allowDownload := confirmAssetDownload
	prepareOnly := false
	for _, arg := range os.Args[1:] {
		switch arg {
		case "--offline":
			allowDownload = func() bool { return false }
		case "--prepare-only":
			prepareOnly = true
		default:
			return fmt.Errorf("unknown option %s", arg)
		}
	}
	if err := prepare(dir, plan, imports(), allowDownload); err != nil {
		return err
	}
	if prepareOnly {
		fmt.Println("Ready.")
		return nil
	}
	cmd := exec.Command(filepath.Join(dir, "Snap-Voxt.exe"))
	cmd.Dir = dir
	return cmd.Start()
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Snap-Voxt:", err)
		if len(os.Args) == 1 && runtime.GOOS == "windows" {
			fmt.Fprintln(os.Stderr, "Press Enter to close.")
			bufio.NewReader(os.Stdin).ReadString('\n')
		}
		os.Exit(1)
	}
}
