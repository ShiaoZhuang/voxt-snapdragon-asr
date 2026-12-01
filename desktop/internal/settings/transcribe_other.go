//go:build !windows && !snapvoxt_policytest

package settings

const (
	Version           = 5
	DefaultTranscribe = "RightOption"
)

func migratePlatformTranscribe(*Settings) {}

func normalizePlatform(*Settings) {}
