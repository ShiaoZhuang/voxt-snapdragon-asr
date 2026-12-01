//go:build !windows

package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

func confirmAssetDownload() bool {
	fmt.Print("Download missing models or runtime files from Hugging Face and GitHub? [y/N] ")
	text, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	return strings.EqualFold(strings.TrimSpace(text), "y")
}
