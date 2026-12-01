//go:build windows || snapvoxt_policytest

package main

import (
	"context"
	"strings"
	"testing"

	"github.com/sgl-project/sglang-omni/Voxt/internal/i18n"
	"github.com/sgl-project/sglang-omni/Voxt/internal/local"
	"github.com/sgl-project/sglang-omni/Voxt/internal/providers"
	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
	"github.com/sgl-project/sglang-omni/Voxt/internal/store"
)

func TestQGenieSettingsPageAndFeatureResolver(t *testing.T) {
	t.Setenv("SNAP_VOXT_QGENIE_URL", "")
	a := &app{}
	if len(services(local.LLM)) != 0 || len(services(local.ASR)) != 0 {
		t.Fatal("catalogue visible without provisioning")
	}
	a.openProviderDialog(local.LLM, "custom")
	if a.provDlg.open {
		t.Fatal("public dialog opened")
	}
	t.Setenv("SNAP_VOXT_QGENIE_URL", "https://company.invalid/team/v1")
	for _, id := range []string{"openai", "codex", "custom"} {
		a.openProviderDialog(local.LLM, id)
		if a.provDlg.open {
			t.Fatal("opened " + id)
		}
	}
	a.keyMasks = map[string]string{settings.QGenieAccount(): ""}
	a.openProviderDialog(local.LLM, settings.QGenieID)
	dialog := a.remoteDialogModel()
	if dialog == nil || dialog.Name != "QGenie" || dialog.HasKeyURL || dialog.ChatGPT != nil || dialog.Endpoint != nil ||
		dialog.Generation != nil || dialog.Key == nil || !strings.Contains(dialog.What, settings.QGenieEndpoint()) ||
		strings.Contains(strings.ToLower(dialog.Key.Info), "keychain") {
		t.Fatalf("wrong managed setup: %+v", dialog)
	}
	if _, label := languageModelOptions(i18n.CurrentTranslator(), []local.Model{{Kind: local.LLM, ID: settings.QGenieID, Name: "QGenie"}}); label != i18n.T("None") {
		t.Fatal("automatic QGenie indicated")
	}
	if a.provDlg.setup().Endpoint != settings.QGenieEndpoint() {
		t.Fatal("dialog did not bind the admin address")
	}
	opened := 0
	services := providers.NewServices(local.NotInstalled{}, func(local.Kind, settings.Provider) string { return "QGenie" }, func(context.Context, settings.Provider) (local.Chat, error) { opened++; return nil, nil }, nil)
	services.SetReady(local.LLM, []settings.Provider{{ID: settings.QGenieID, Endpoint: settings.QGenieEndpoint(), Model: "model"}})
	prefs := settings.Defaults()
	prefs.Features.Translate.Fallback = settings.QGenieID
	prefs.Models.LLMSwitch = true
	resolve := resolver(services)
	if _, err := resolve(context.Background(), store.KindTranslate, prefs, false); err != nil || opened != 0 {
		t.Fatalf("implicit network choice %d %v", opened, err)
	}
	prefs.Features.Translate.LLM = settings.QGenieID
	if _, err := resolve(context.Background(), store.KindTranslate, prefs, false); err != nil || opened != 1 {
		t.Fatalf("explicit choice not opened %d %v", opened, err)
	}
	prefs.Features.Transcribe.Enhance = true
	prefs.Features.Transcribe.LLM = settings.QGenieID
	if _, err := resolve(context.Background(), store.KindTranscribe, prefs, false); err != nil || opened != 1 {
		t.Fatalf("transcription picked a remote model %d %v", opened, err)
	}
}
