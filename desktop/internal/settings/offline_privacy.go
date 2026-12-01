package settings

// OfflineDesktop identifies the Windows distribution with local speech recognition.
const OfflineDesktop = ManagedTextServices

// ApplyOfflinePrivacy enforces the Windows privacy choices on a snapshot. It retains
// the user's text, terms, profiles and history consent. Terms still correct aliases locally.
func (s *Settings) ApplyOfflinePrivacy() {
	s.Privacy = Privacy{KeepHistory: s.Privacy.KeepHistory}
	s.Features.Transcribe.Enhance = false
	s.Features.Transcribe.LLM = ""
	s.Features.Meeting.NoAutoSummary = true
	s.Features.Meeting.Mode = "recording"
	s.AppEnhancement.Enabled = false
	s.Dictionary.Learn = false
	s.Dictionary.ASRHints = false
	s.Dictionary.Glossary = false
	s.Dictionary.NotesOff = true
}
