package settings

import (
	"strings"
)

// normalizeWindowsProviders discards public setups and assignments from older profiles.
// A changed deployment requires a fresh setup, credential and explicit feature assignment.
func normalizeWindowsProviders(s *Settings) {
	root := QGenieEndpoint()
	var saved []Provider
	for _, p := range s.Providers.LLM {
		if root != "" && p.ID == QGenieID && p.Endpoint == root && strings.TrimSpace(p.Model) != "" {
			saved = []Provider{{ID: QGenieID, Endpoint: root, Model: strings.TrimSpace(p.Model)}}
			break
		}
	}
	for _, f := range []*Feature{&s.Features.Transcribe.Feature, &s.Features.Translate.Feature, &s.Features.Rewrite.Feature, &s.Features.Meeting.Feature} {
		for _, old := range s.Providers.ASR {
			if old.ID == f.ASR {
				f.ASR = ""
				break
			}
		}
		if len(saved) == 0 || f.LLM != QGenieID {
			f.LLM = ""
		}
	}
	s.Providers = Providers{LLM: saved}
	s.Features.Transcribe.LLM = ""
	s.Models.LLMSwitch = false
	s.Features.Translate.Fallback = ""
}
