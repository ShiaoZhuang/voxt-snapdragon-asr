package omni

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/sgl-project/sglang-omni/Voxt/internal/asr"
)

func TestShortPreviewQualityAndLatency(t *testing.T) {
	p := os.Getenv("VOXT_SHORT_DIR")
	var items map[string]string
	data, err := os.ReadFile(filepath.Join(p, "items.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &items); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(items))
	for k := range items {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	t.Setenv("VOXTNEW_DRAFT_BITS", "4")
	rt := NewRuntime(Config{Binary: os.Getenv("VOXT_PROBE_SERVER"), Snapdragon: true, Log: func(level, msg string) {
		if strings.Contains(msg, "stream session=") || level == "error" {
			t.Log(msg)
		}
	}})
	defer rt.Close()
	model := os.Getenv("VOXT_LOCAL_MODEL_DIR")
	a, err := NewASR(rt, ASRAccurate, model)
	if err != nil {
		t.Fatal(err)
	}
	a = a.WithDraft(model)
	output, err := os.Create(filepath.Join(os.Getenv("VOXT_SHORT_RESULTS"), "timings.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	type eventTimes struct {
		FirstMS, FinalMS int64
		Text             string
		Error            error
	}
	once := make(map[string]string)
	for _, k := range keys {
		pcm, err := os.ReadFile(filepath.Join(p, k+".pcm"))
		if err != nil {
			t.Fatal(err)
		}
		result, err := a.Transcribe(t.Context(), asr.FileRequest{Audio: pcm, Format: "pcm", SampleRate: 16000})
		if err != nil {
			t.Fatal(err)
		}
		once[k] = result.Text
	}
	for round := 0; round < 2; round++ {
		for i, k := range keys {
			pcm, err := os.ReadFile(filepath.Join(p, k+".pcm"))
			if err != nil {
				t.Fatal(err)
			}
			// Reverse each clip's ordering on round two to balance warm-state effects.
			for j := 0; j < 4; j++ {
				arm := (i + j) % 4
				if round == 1 {
					arm = (i + 3 - j) % 4
				}
				mode := arm % 2
				cache := []string{"basic", "enhanced"}[arm/2]
				t.Setenv("VOXT_TEST_SHORT_PREVIEW", fmt.Sprint(mode))
				st, err := a.Open(t.Context(), asr.StreamRequest{SessionID: fmt.Sprintf("short-%s-%d-%s-%d", k, round, cache, mode), SampleRate: 16000, StreamingCacheMode: cache, LiveResult: true})
				if err != nil {
					t.Fatal(err)
				}
				done := make(chan eventTimes, 1)
				start := time.Now()
				go func() {
					result := eventTimes{FirstMS: -1}
					for e := range st.Events() {
						ms := time.Since(start).Milliseconds()
						if e.Err != nil {
							result.Error = e.Err
							break
						}
						if strings.TrimSpace(e.Text) != "" && result.FirstMS < 0 {
							result.FirstMS = ms
						}
						if e.Kind == asr.EventFinal {
							result.FinalMS = ms
							result.Text = e.Text
							break
						}
					}
					done <- result
				}()
				for b := 0; b < len(pcm); b += 640 {
					end := min(b+640, len(pcm))
					time.Sleep(time.Until(start.Add(time.Second * time.Duration(end) / 32000)))
					if err := st.Send(pcm[b:end]); err != nil {
						t.Fatal(err)
					}
				}
				stop := time.Since(start).Milliseconds()
				if err = st.Finish(); err != nil {
					t.Fatal(err)
				}
				var v eventTimes
				select {
				case v = <-done:
				case <-time.After(30 * time.Second):
					t.Fatal("final timeout")
				}
				st.Close()
				if v.Error != nil || v.FinalMS == 0 {
					t.Fatalf("final %+v", v)
				}
				if err = json.NewEncoder(output).Encode(map[string]any{"clip": k, "round": round, "cache": cache, "early": mode, "first_ms": v.FirstMS, "stop_ms": stop, "tail_ms": v.FinalMS - stop, "text": v.Text, "reference": items[k], "oneshot": once[k], "matches_oneshot": v.Text == once[k]}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
