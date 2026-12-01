package main

import (
	"context"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sgl-project/sglang-omni/Voxt/internal/asr"
	"github.com/sgl-project/sglang-omni/Voxt/internal/helper/proto"
	"github.com/sgl-project/sglang-omni/Voxt/internal/omni"
	"github.com/sgl-project/sglang-omni/Voxt/internal/session"
	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
	"github.com/sgl-project/sglang-omni/Voxt/internal/store"
)

func TestEnterpriseDictationDefault(t *testing.T) {
	t.Setenv("VOXT_SNAPDRAGON_MODELS", t.TempDir())
	if mode := settings.Defaults().Features.Transcribe.EffectiveStreamingCacheMode(); mode != "enhanced" {
		t.Fatalf("enterprise dictation default = %q", mode)
	}
}

type replayMicrophone struct {
	pcm           []byte
	drained, stop chan struct{}
}

func (m *replayMicrophone) Record(ctx context.Context, id string, _ proto.CaptureParams, emit func(session.AudioEvent)) (proto.CaptureResult, error) {
	emit(session.AudioEvent{Started: &proto.CaptureStartedParams{Job: id, SampleRate: 16000}})
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	seq := 0
	for offset := 0; offset < len(m.pcm); offset += 640 {
		select {
		case <-ctx.Done():
			return proto.CaptureResult{}, ctx.Err()
		case <-m.stop:
			return proto.CaptureResult{Reason: proto.CaptureStopped, Frames: seq}, nil
		case <-tick.C:
		}
		emit(session.AudioEvent{PCM: &proto.PCMParams{Job: id, Seq: seq, Data: m.pcm[offset:min(offset+640, len(m.pcm))]}})
		seq++
	}
	close(m.drained)
	select {
	case <-ctx.Done():
		return proto.CaptureResult{}, ctx.Err()
	case <-m.stop:
		return proto.CaptureResult{Reason: proto.CaptureStopped, Frames: seq}, nil
	}
}

func (m *replayMicrophone) Stop(context.Context, string) error {
	close(m.stop)
	return nil
}

// Replay real PCM through the production session and local ASR provider. The full
// desktop hotkey, UI delivery and history paths are covered by TestSessionEndToEnd.
func TestEnterpriseDictationReplay(t *testing.T) {
	server := os.Getenv("VOXT_TEST_ASR_SERVER")
	if server == "" {
		t.Skip("set VOXT_TEST_ASR_SERVER, VOXT_TEST_MODEL_DIR and VOXT_TEST_WAV for real ASR")
	}
	raw, err := os.ReadFile(os.Getenv("VOXT_TEST_WAV"))
	if err != nil {
		t.Fatal(err)
	}
	pcm, rate, channels, err := asr.ReadWAV(raw)
	if err != nil || rate != 16000 || channels != 1 {
		t.Fatalf("expected 16 kHz mono WAV: %v, %v, %v", rate, channels, err)
	}
	var requests, finals, fullMel, transforms atomic.Int32
	cfgLog := func(level, msg string) {
		switch {
		case strings.Contains(msg, "stream session=") && strings.Contains(msg, " requested_cache_mode="):
			requests.Add(1)
			for _, field := range []string{"requested_cache_mode=enhanced", "streaming_cache_mode=basic", "incremental_mel_used=false", "incremental_mel_verified=false", "incremental_mel_fallback=false"} {
				if !strings.Contains(" "+msg+" ", " "+field+" ") {
					t.Errorf("dictation request missing %s: %s", field, msg)
				}
			}
			if strings.Contains(msg, " final=true ") {
				finals.Add(1)
			}
		case strings.Contains(msg, "RC2_PROBE_FULL "):
			fullMel.Add(1)
		case strings.Contains(msg, "RC2_PROBE_TRANSFORM "):
			transforms.Add(1)
		case strings.Contains(msg, "RC2_PROBE_REQUEST"), level == "error":
		default:
			return
		}
		t.Log(msg)
	}
	rt := omni.NewRuntime(omni.Config{Binary: server, Snapdragon: true, Log: cfgLog})
	defer rt.Close()
	models := os.Getenv("VOXT_TEST_MODEL_DIR")
	a, err := omni.NewASR(rt, omni.ASRAccurate, models)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("VOXTNEW_DRAFT_BITS", "4")
	a = a.WithDraft(models)
	a.Warm()
	t.Setenv("VOXT_SNAPDRAGON_MODELS", models)
	cfg := session.Config{
		Settings: settings.Defaults,
		Locale:   func() string { return "zh-Hans" },
		Resolve: func(context.Context, session.Kind, settings.Settings, bool) (session.Services, error) {
			return session.Services{ASR: a, ASRInfo: session.Model{ID: omni.ASRAccurate}}, nil
		},
	}
	mic := &replayMicrophone{pcm: pcm, drained: make(chan struct{}), stop: make(chan struct{})}
	cfg.Audio = mic
	result := make(chan session.Snapshot, 1)
	cfg.OnChange = func(s session.Snapshot) {
		if s.State.Ended() {
			select {
			case result <- s:
			default:
			}
		}
	}
	mgr := session.New(cfg)
	defer mgr.Close()
	id, err := mgr.Start(session.StartRequest{Kind: store.KindTranscribe, Try: true})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case s := <-result:
		t.Fatalf("session ended before stop: %s %+v", s.State, s.Problem)
	case <-mic.drained:
	case <-time.After(2 * time.Minute):
		t.Fatal("microphone replay timed out")
	}
	mgr.Stop(id)
	select {
	case s := <-result:
		if s.State != session.Done || s.Problem != nil || strings.TrimSpace(s.Result) == "" {
			t.Fatalf("state=%s result=%q problem=%+v", s.State, s.Result, s.Problem)
		}
		if finals.Load() != 1 {
			t.Fatalf("got %d final request diagnostics", finals.Load())
		}
		if fullMel.Load() != 0 || transforms.Load() != 0 {
			if fullMel.Load() != requests.Load() || transforms.Load() != requests.Load() {
				t.Fatalf("%d requests, %d full Mel calls, %d transforms", requests.Load(), fullMel.Load(), transforms.Load())
			}
		}
		t.Logf("dictation final: %s", s.Result)
	case <-time.After(time.Minute):
		t.Fatal("no final session result")
	}
}
