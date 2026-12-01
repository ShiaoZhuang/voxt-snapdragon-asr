package settings

const (
	Version           = 6
	DefaultTranscribe = "CapsLock"
)

// Pilot 1 shipped the tap chord below. Only replace that single default,
// keeping a user's removed, additional, custom or differently triggered keys.
func migratePlatformTranscribe(s *Settings) {
	keys := s.Features.Transcribe.Hotkeys
	if s.Version < 6 && len(keys) == 1 && oldDefault(keys[0], "Control+Option+Space") {
		keys[0] = Hotkey{Keys: DefaultTranscribe, Trigger: TriggerTap}
	}
}
