package omni

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sgl-project/sglang-omni/Voxt/internal/asr"
)

// Same 24.78-second fixture as bench_cache_modes.public_fixture. Pin the PCM
// digest so input drift (including changed gaps) cannot silently pass.
func longMelAudio(t *testing.T) []byte {
	var pcm []byte
	for i, id := range []string{"zh-filler-1", "mix-1", "zh-filler-2"} {
		data, err := os.ReadFile(filepath.Join(os.Getenv("VOXT_LONG_EVAL"), id+".wav"))
		if err != nil {
			t.Fatal(err)
		}
		clip, rate, channels, err := asr.ReadWAV(data)
		if err != nil || rate != 16000 || channels != 1 {
			t.Fatalf("invalid %s: rate=%d channels=%d err=%v", id, rate, channels, err)
		}
		if i > 0 {
			pcm = append(pcm, make([]byte, 25600)...)
		}
		pcm = append(pcm, clip...)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(pcm)); got != "44c49d311ce5d7e8341c53a81277db3e97bc8e12c0b71cb01c37799dc72bdfdf" {
		t.Fatalf("unexpected long fixture SHA256: %s", got)
	}
	return pcm
}

type melRun struct {
	Arm           string
	Round         int
	RequestMS     int
	StopToFinalMS int64
	FinalText     string
	AudioEndsMS   []int
}

// Each mode uses the Pilot worker with its normal single in-flight request.
// Coalescing due to backend load is observable in AudioEndsMS.
func pacedMelRun(t *testing.T, a *ASR, pcm []byte, arm string, round int, steps <-chan string) melRun {
	mode := "enhanced"
	if arm == "full-only" {
		mode = "basic"
	}
	id := fmt.Sprintf("long-mel-%d-%s", round, arm)
	st, err := a.Open(t.Context(), asr.StreamRequest{SessionID: id, SampleRate: 16000, StreamingCacheMode: mode, LiveResult: true})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	type finalEvent struct {
		at   time.Time
		text string
		err  error
	}
	done := make(chan finalEvent, 1)
	go func() {
		for e := range st.Events() {
			if e.Err != nil || e.Kind == asr.EventFinal {
				done <- finalEvent{time.Now(), e.Text, e.Err}
				return
			}
		}
		done <- finalEvent{err: fmt.Errorf("stream closed without final")}
	}()
	start := time.Now()
	for offset := 0; offset < len(pcm); offset += 640 {
		end := min(offset+640, len(pcm))
		time.Sleep(time.Until(start.Add(time.Second * time.Duration(end) / 32000)))
		if err := st.Send(pcm[offset:end]); err != nil {
			t.Fatal(err)
		}
	}
	stop := time.Now()
	if err := st.Finish(); err != nil {
		t.Fatal(err)
	}
	r := melRun{Arm: arm, Round: round}
	select {
	case ev := <-done:
		if ev.err != nil || strings.TrimSpace(ev.text) == "" || ev.at.Before(stop) {
			t.Fatalf("invalid final: %+v", ev)
		}
		r.StopToFinalMS = ev.at.Sub(stop).Milliseconds()
		r.FinalText = ev.text
	case <-time.After(90 * time.Second):
		t.Fatal("timed out waiting for final")
	}
	cached, final := false, false
	for len(steps) > 0 {
		line := <-steps
		fields := map[string]string{}
		for _, f := range strings.Fields(line) {
			k, v, ok := strings.Cut(f, "=")
			if ok {
				fields[k] = v
			}
		}
		if fields["session"] != id || final || fields["streaming_cache_mode"] != mode || fields["incremental_mel_verified"] != strconv.FormatBool(mode == "enhanced") || fields["incremental_mel_used"] != fields["incremental_mel_verified"] || fields["incremental_mel_fallback"] != "false" {
			t.Fatalf("bad mode, failed preview or unexpected step: %s", line)
		}
		number := func(k string) int {
			n, err := strconv.Atoi(fields[k])
			if err != nil || n < 0 {
				t.Fatalf("bad %s in %s", k, line)
			}
			return n
		}
		if number("step") != len(r.AudioEndsMS) {
			t.Fatalf("missing step: %s", line)
		}
		r.RequestMS += number("request_ms")
		r.AudioEndsMS = append(r.AudioEndsMS, number("audio_ms"))
		cached = cached || number("prompt_cached_positions") > 0
		final = fields["final"] == "true"
	}
	if !final || !cached || len(r.AudioEndsMS) < 2 || r.AudioEndsMS[len(r.AudioEndsMS)-1] != len(pcm)/32 {
		t.Fatalf("incomplete long run: %+v", r)
	}
	return r
}

func TestEnhancedLongMel(t *testing.T) {
	pcm := longMelAudio(t)
	t.Setenv("VOXTNEW_DRAFT_BITS", "4")
	t.Setenv("VOXT_PREVIEW_WINDOW_LOOKAHEAD", "1")
	t.Setenv("VOXT_VERIFY_INCREMENTAL_MEL", "1")
	steps := make(chan string, 64)
	rt := NewRuntime(Config{Binary: os.Getenv("VOXT_PROBE_SERVER"), Snapdragon: true, Log: func(level, msg string) {
		if strings.Contains(msg, "stream session=long-mel-") {
			t.Log(msg)
			steps <- msg
		}
		if level == "error" || strings.Contains(msg, "using device") || strings.Contains(msg, "mtmd_backends:") {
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
	// One common warm-up on the entire fixture, outside all reported times.
	if _, err = a.Transcribe(t.Context(), asr.FileRequest{Audio: pcm, Format: "pcm", SampleRate: 16000}); err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(filepath.Join(os.Getenv("VOXT_LONG_RESULTS"), "runs.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	var baseline string
	var baselineEnds []int
	sameEnds := true
	allEqual := true
	for round, order := range [][]string{{"dual", "full-only"}, {"full-only", "dual"}} {
		var pair []melRun
		for _, arm := range order {
			t.Logf("[voxt] Long replay %d/2: %s", round+1, arm)
			r := pacedMelRun(t, a, pcm, arm, round+1, steps)
			if err = json.NewEncoder(out).Encode(r); err != nil {
				t.Fatal(err)
			}
			if baseline == "" {
				baseline = r.FinalText
				baselineEnds = r.AudioEndsMS
			}
			sameEnds = sameEnds && slices.Equal(baselineEnds, r.AudioEndsMS)
			allEqual = allEqual && r.FinalText == baseline
			pair = append(pair, r)
			t.Logf("[voxt] %s | %d requests | cumulative %d ms | stop to final %d ms", arm, len(r.AudioEndsMS), r.RequestMS, r.StopToFinalMS)
		}
		t.Logf("[voxt] Pair %d: same executed audio endpoints=%t, exact final text=%t", round+1, slices.Equal(pair[0].AudioEndsMS, pair[1].AudioEndsMS), pair[0].FinalText == pair[1].FinalText)
	}
	if !sameEnds {
		t.Log("[voxt] Load coalesced different previews; checking the same 13 audio prefixes on both paths.")
		fixedMelPair(t, a, pcm)
	}
	if !allEqual {
		t.Fatal("final transcripts differ; inspect runs.jsonl")
	}
}

// If live coalescing gave the modes different workloads, isolate cumulative
// inference time with identical input prefixes. Keep these out of STOP latency.
func fixedMelPair(t *testing.T, a *ASR, pcm []byte) {
	l, err := a.rt.acquire(t.Context(), a.spec, a.dir, a.draft)
	if err != nil {
		t.Fatal(err)
	}
	defer l.release()
	out, err := os.Create(filepath.Join(os.Getenv("VOXT_LONG_RESULTS"), "fixed.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	var expected []string
	for _, arm := range []string{"dual", "full-only"} {
		mode := "enhanced"
		if arm == "full-only" {
			mode = "basic"
		}
		p := previewRequest{session: "fixed-" + arm}
		var texts []string
		var total time.Duration
		for boundary := previewChunkBytes; ; boundary += previewChunkBytes {
			end := min(boundary, len(pcm))
			if end < len(pcm) && end%(4*previewChunkBytes) == 0 {
				end = min(end+80, len(pcm))
			}
			p.final = end == len(pcm)
			spec := a.spec.ASR
			req := finalRequest{pcm: pcm[:end], cacheMode: mode, cumulative: &p, preview: !p.final, layout: spec.AudioLayout, maxTokens: spec.tokenBudget(asr.Duration(pcm[:end], sampleRate))}
			start := time.Now()
			r, err := transcribe(t.Context(), l, req, a.rt.cfg.StallTimeout)
			elapsed := time.Since(start)
			if err != nil {
				t.Fatal(err)
			}
			m := r.previewMeta
			if r.length || m.Raw == nil || m.StreamingCacheMode != mode || m.IncrementalMelFallback || m.IncrementalMelUsed != (arm == "dual") || m.IncrementalMelVerified != (arm == "dual") {
				t.Fatalf("unexpected fixed replay state at %s step %d", arm, p.step)
			}
			texts = append(texts, r.text)
			total += elapsed
			if err := json.NewEncoder(out).Encode(map[string]any{"arm": arm, "step": p.step, "samples": end / 2, "request_ms": elapsed.Milliseconds(), "final": p.final, "text": r.text}); err != nil {
				t.Fatal(err)
			}
			if p.final {
				break
			}
			p.previous = *m.Raw
			p.step++
		}
		t.Logf("[voxt] Fixed %s | %d identical input boundaries | cumulative %d ms", arm, len(texts), total.Milliseconds())
		if expected == nil {
			expected = texts
			continue
		}
		sameFinal := texts[len(texts)-1] == expected[len(expected)-1]
		t.Logf("[voxt] Fixed pair: exact final text=%t, exact all previews=%t", sameFinal, slices.Equal(expected, texts))
		if !sameFinal {
			t.Fatal("final text differed at fixed endpoints; see fixed.jsonl")
		}
	}
}
