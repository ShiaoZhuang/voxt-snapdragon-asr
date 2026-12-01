package settings

import (
	"testing"
)

func TestQGenieSettingsMigration(t *testing.T) {
	t.Setenv("SNAP_VOXT_QGENIE_URL", "https://company.invalid/tenant/v1")
	s := Defaults()
	s.Providers.ASR = []Provider{{ID: "openai"}}
	s.Providers.LLM = []Provider{{ID: "codex"}, {ID: "custom", Endpoint: QGenieEndpoint()}, {ID: QGenieID, Endpoint: QGenieEndpoint(), Model: "text", Generation: Generation{ExtraBodyJSON: `{"tools":[{}]}`}}}
	s.Features.Transcribe.ASR = "openai"
	s.Features.Transcribe.LLM = QGenieID
	s.Features.Translate.LLM = "codex"
	s.Features.Translate.Fallback = QGenieID
	s.Features.Rewrite.LLM = QGenieID
	s.Models.LLMSwitch = true
	normalizeWindowsProviders(&s)
	if len(s.Providers.ASR) != 0 || len(s.Providers.LLM) != 1 || s.Providers.LLM[0].Generation.ExtraBodyJSON != "" ||
		s.Features.Transcribe.ASR != "" || s.Features.Transcribe.LLM != "" || s.Features.Translate.LLM != "" || s.Features.Translate.Fallback != "" || s.Models.LLMSwitch || s.Features.Rewrite.LLM != QGenieID {
		t.Fatal("legacy provider/routing migration failed")
	}
	t.Setenv("SNAP_VOXT_QGENIE_URL", "https://company.invalid/new/v1")
	normalizeWindowsProviders(&s)
	if len(s.Providers.LLM) != 0 || s.Features.Rewrite.LLM != "" {
		t.Fatal("assignment survived an address change")
	}
}
