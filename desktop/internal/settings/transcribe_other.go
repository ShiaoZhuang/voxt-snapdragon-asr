//go:build !windows

package settings

const (
	Version           = 5
	DefaultTranscribe = "RightOption"
)

func migratePlatformTranscribe(*Settings) {}
