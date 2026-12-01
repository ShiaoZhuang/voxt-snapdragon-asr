//go:build !windows

package childprocess

import "os/exec"

func Background(cmd *exec.Cmd) {}
