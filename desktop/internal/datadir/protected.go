// Package-level operations for moving profile data without moving its fixed model library.
package datadir

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
	"voxt/portable/paths"
)

// Protection preserves the fixed model directory even if a legacy location, reset or
// move points to its parent. Store both names when the model path uses a junction.
type Protection struct{ roots []string }

func ProfileProtection() (Protection, error) {
	if !settings.OfflineDesktop {
		return Protection{}, nil
	}
	root, err := paths.Models()
	if err != nil {
		return Protection{}, err
	}
	return protect(root)
}

func protect(root string) (Protection, error) {
	physical, err := physicalPath(root)
	if err != nil {
		return Protection{}, err
	}
	return Protection{roots: []string{filepath.Clean(root), physical}}, nil
}

// The destination of a move or a fresh model install may not exist yet.
func physicalPath(name string) (string, error) {
	p, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(p)
	if err == nil {
		return resolved, nil
	}
	if !errors.Is(err, fs.ErrNotExist) || filepath.Dir(p) == p {
		return "", err
	}
	if _, linkErr := os.Lstat(p); linkErr == nil {
		return "", err
	} // dangling junction/symlink
	parent, err := physicalPath(filepath.Dir(p))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(p)), nil
}

func samePath(a, b string) bool { rel, err := filepath.Rel(a, b); return err == nil && rel == "." }

func below(root, name string) bool {
	rel, err := filepath.Rel(root, name)
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}

// exclusions returns paths relative to dir; "." protects its complete tree.
func (p Protection) exclusions(dir string) ([]string, error) {
	if len(p.roots) == 0 {
		return nil, nil
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	real, err := physicalPath(dir)
	if err != nil {
		return nil, err
	}
	var excluded []string
	for _, base := range []string{abs, real} {
		for _, root := range p.roots {
			if below(root, base) {
				return []string{"."}, nil
			}
			if below(base, root) {
				rel, _ := filepath.Rel(base, root)
				if !slices.Contains(excluded, rel) {
					excluded = append(excluded, rel)
				}
			}
		}
	}
	return excluded, nil
}

// Contains reports whether a legacy data or recordings directory is inside the fixed model library.
func (p Protection) Contains(dir string) (bool, error) {
	list, err := p.exclusions(dir)
	return slices.Contains(list, "."), err
}

// MoveSkip protects the library on both sides. A legacy profile can contain an
// unrelated "models" directory that collides with the fixed destination library.
func (p Protection) MoveSkip(from, to string, skipDB bool) (func(string) bool, error) {
	var roots []string
	for _, dir := range []string{from, to} {
		list, err := p.exclusions(dir)
		if err != nil {
			return nil, err
		}
		if slices.Contains(list, ".") {
			return nil, fmt.Errorf("the model directory cannot be used for profile data: %s", dir)
		}
		roots = append(roots, list...)
	}
	return func(rel string) bool {
		for _, root := range roots {
			if below(root, rel) {
				return true
			}
		}
		return SkipData(rel, skipDB)
	}, nil
}

// Remove removes a profile or a failed destination. If it encloses the model
// directory, leave the necessary ancestors and remove only their other entries.
func (p Protection) Remove(dir string, keepLocation bool) error {
	if dir == "" {
		return nil
	}
	if !filepath.IsAbs(dir) || filepath.Dir(filepath.Clean(dir)) == filepath.Clean(dir) {
		return fmt.Errorf("refusing to remove a non-profile directory: %s", dir)
	}
	excluded, err := p.exclusions(dir)
	if err != nil {
		return err
	}
	return removeExcept(dir, excluded, keepLocation)
}

func removeExcept(dir string, excluded []string, keepLocation bool) error {
	if slices.Contains(excluded, ".") {
		return nil
	}
	if len(excluded) == 0 && !keepLocation {
		return os.RemoveAll(dir)
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var failures []error
	for _, e := range entries {
		if keepLocation && (e.Name() == LocationFile || e.Name() == MoveFile || e.Name() == ResetFile) {
			continue
		}
		var child []string
		for _, rel := range excluded {
			if below(e.Name(), rel) {
				r, _ := filepath.Rel(e.Name(), rel)
				child = append(child, r)
			}
		}
		if err := removeExcept(filepath.Join(dir, e.Name()), child, false); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func checkMoveRoots(from, to string) error {
	if !filepath.IsAbs(from) || !filepath.IsAbs(to) {
		return errors.New("profile paths must be absolute")
	}
	src, err := physicalPath(from)
	if err != nil {
		return err
	}
	dst, err := physicalPath(to)
	if err != nil {
		return err
	}
	if filepath.Dir(src) == src || filepath.Dir(dst) == dst || below(src, dst) || below(dst, src) {
		return errors.New("the source and destination folders must be separate")
	}
	return nil
}

// A target symlink can otherwise send a truncate or database rewrite into the
// model library when copying back to a prior profile.
func checkTargetLinks(root, rel string) error {
	for p := filepath.Join(root, rel); ; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err == nil && info.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("the destination contains a link: %s", p)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if filepath.Clean(p) == filepath.Clean(root) {
			return nil
		}
	}
}
