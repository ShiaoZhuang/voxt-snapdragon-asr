package omni

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sgl-project/sglang-omni/Voxt/internal/asr"
	"github.com/sgl-project/sglang-omni/Voxt/internal/omni/omnitest"
)

func TestCumulativePreview(t *testing.T) {
	t.Setenv("VOXT_PREVIEW_WINDOW_LOOKAHEAD", "")
	makeStream := func(t *testing.T) (*fake, asr.Stream) {
		f := newFake(t, omnitest.Opts{Text: "修订{n}", Delay: 100 * time.Millisecond}, func(c *Config) { c.Snapdragon = true })
		a := f.asr(t, ASRAccurate)
		if !a.Caps().Stream {
			t.Fatal("the packaged local provider must advertise live text")
		}
		st, err := a.Open(t.Context(), asr.StreamRequest{SessionID: "recording1", SampleRate: sampleRate, Prompt: "hint"})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(st.Close)
		return f, st
	}
	send := func(t *testing.T, st asr.Stream, size int) {
		if err := st.Send(make([]byte, size)); err != nil {
			t.Fatal(err)
		}
	}
	partial := func(t *testing.T, st asr.Stream, want string) {
		t.Helper()
		select {
		case e := <-st.Events():
			if e.Kind != asr.EventPartial || e.Text != want {
				t.Fatalf("expected %q replacement, got %+v", want, e)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no preview while recording")
		}
	}
	finish := func(t *testing.T, st asr.Stream, want string) {
		t.Helper()
		if err := st.Finish(); err != nil {
			t.Fatal(err)
		}
		if err := st.Finish(); err != nil {
			t.Fatal(err)
		}
		ev := drain(t, st)
		if len(ev) != 1 || ev[0].Kind != asr.EventFinal || ev[0].Text != want {
			t.Fatalf("final %+v", ev)
		}
	}
	t.Run("late decoder coalesces to newest whole chunk and flushes tail", func(t *testing.T) {
		f, st := makeStream(t)
		send(t, st, previewChunkBytes)
		eventually(t, "first request", func() bool { return len(f.records("final")) == 1 })
		// The first request is still in flight as another four chunks and a tail arrive.
		for range 4 {
			send(t, st, previewChunkBytes)
		}
		send(t, st, 222)
		partial(t, st, "修订1")
		partial(t, st, "修订2")
		finish(t, st, "修订3")
		r := f.records("final")
		if len(r) != 3 {
			t.Fatalf("%d requests, wanted 3", len(r))
		}
		for i, size := range []int{previewChunkBytes, 5 * previewChunkBytes, 5*previewChunkBytes + 222} {
			m := r[i].Fields
			if r[i].Samples != size/2 || m["preview_session"] != "recording1" || m["preview_step"] != itoa(i) ||
				m["previous_raw"] != []string{"", "language Chinese<asr_text>修订1", "language Chinese<asr_text>修订2"}[i] ||
				(m["preview_final"] == "true") != (i == 2) || m["language"] != "" || m["prompt"] != "hint" {
				t.Fatalf("step %d: %+v", i, r[i])
			}
		}
	})
	t.Run("lookahead coalesces to newest eligible prefix while decoder is busy", func(t *testing.T) {
		t.Setenv("VOXT_PREVIEW_WINDOW_LOOKAHEAD", "1")
		f, st := makeStream(t)
		send(t, st, previewChunkBytes)
		eventually(t, "first request", func() bool { return len(f.records("final")) == 1 })
		// 8 s + 39 samples is too soon for the 8 s window. Skip the 4 s update.
		send(t, st, 3*previewChunkBytes+39*2)
		partial(t, st, "修订1")
		partial(t, st, "修订2")
		send(t, st, 2)
		partial(t, st, "修订3")
		// The lookahead does not shift the following 10 s boundary.
		send(t, st, previewChunkBytes-40*2)
		partial(t, st, "修订4")
		finish(t, st, "修订4")
		r := f.records("final")
		want := []int{2 * sampleRate, 6 * sampleRate, 8*sampleRate + 40, 10 * sampleRate}
		if len(r) != len(want) {
			t.Fatalf("got %d requests, want %d", len(r), len(want))
		}
		for i, n := range want {
			if r[i].Samples != n || r[i].Fields["preview_step"] != itoa(i) {
				t.Fatalf("step %d: got %d samples, want %d", i, r[i].Samples, n)
			}
		}
	})
	for _, tail := range []int{0, 39} {
		t.Run(fmt.Sprintf("stop before lookahead with %d extra samples", tail), func(t *testing.T) {
			t.Setenv("VOXT_PREVIEW_WINDOW_LOOKAHEAD", "1")
			f, st := makeStream(t)
			send(t, st, (8*sampleRate+tail)*2)
			partial(t, st, "修订1")
			finish(t, st, "修订2")
			r := f.records("final")
			if len(r) != 2 || r[0].Samples != 6*sampleRate || r[1].Samples != 8*sampleRate+tail || r[1].Fields["preview_final"] != "true" {
				t.Fatalf("stop did not flush the actual tail: %+v", r)
			}
		})
	}
	t.Run("no new samples reuses in-flight result", func(t *testing.T) {
		f, st := makeStream(t)
		send(t, st, previewChunkBytes)
		eventually(t, "in-flight request", func() bool { return len(f.records("final")) == 1 })
		finish(t, st, "修订1")
		if len(f.records("final")) != 1 {
			t.Fatal("redundant offline pass")
		}
	})
	t.Run("short capture flushes once", func(t *testing.T) {
		f, st := makeStream(t)
		send(t, st, 1024)
		finish(t, st, "修订1")
		r := f.records("final")
		if len(r) != 1 || r[0].Samples != 512 || r[0].Fields["preview_final"] != "true" || r[0].Fields["preview_step"] != "0" {
			t.Fatal(r)
		}
	})
	t.Run("empty capture does not request audio", func(t *testing.T) {
		f, st := makeStream(t)
		finish(t, st, "")
		if len(f.records("final")) != 0 {
			t.Fatal("requested empty audio")
		}
	})
}

func TestCumulativeCancelInFlight(t *testing.T) {
	f := newFake(t, omnitest.Opts{Mode: omnitest.ModeStall}, func(c *Config) { c.Snapdragon = true })
	a := f.asr(t, ASRAccurate)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	st, err := a.Open(ctx, asr.StreamRequest{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Send(make([]byte, previewChunkBytes)); err != nil {
		t.Fatal(err)
	}
	eventually(t, "pending request", func() bool { return len(f.records("final")) == 1 })
	cancel()
	e := drain(t, st)
	if len(e) != 1 || e[0].Kind != asr.EventError {
		t.Fatalf("cancelled events %+v", e)
	}
}

// A cold model can get hours of already recorded audio in one Send. Each
// window is bounded and the final text covers each source sample once.
func TestCumulativeLongRecording(t *testing.T) {
	f := newFake(t, omnitest.Opts{Text: "part{n}", RecordAudio: true}, func(c *Config) { c.Snapdragon = true })
	a := f.asr(t, ASRAccurate)
	st, err := a.Open(t.Context(), asr.StreamRequest{SessionID: "long"})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	pcm := make([]byte, (125*sampleRate+37)*2)
	for i := 0; i < len(pcm)/2; i++ {
		binary.LittleEndian.PutUint16(pcm[i*2:], uint16(i*31337))
	}
	if err := st.Send(pcm); err != nil {
		t.Fatal(err)
	}
	if err := st.Finish(); err != nil {
		t.Fatal(err)
	}
	events := drain(t, st)
	records := f.records("final")
	var recovered []byte
	var parts []string
	var lastSession string
	for i, r := range records {
		key := r.Fields["preview_session"]
		if key == lastSession || r.Fields["previous_raw"] != "" || r.Fields["preview_step"] != "0" ||
			r.Samples > sampleRate*60 || r.Fields["preview_final"] != "true" {
			t.Fatalf("request %d reused state or exceeded limit: %d samples, session %s", i, r.Samples, key)
		}
		block, err := base64.StdEncoding.DecodeString(r.Audio)
		if err != nil {
			t.Fatal(err)
		}
		recovered = append(recovered, block...)
		lastSession = key
		parts = append(parts, fmt.Sprintf("part%d", i+1))
	}
	if len(records) < 3 || !bytes.Equal(recovered, pcm) {
		t.Fatalf("split %d samples among %d requests; recovered %d", len(pcm)/2, len(records), len(recovered)/2)
	}
	if len(events) != 1 || events[0].Kind != asr.EventFinal || events[0].Text != strings.Join(parts, " ") || events[0].Result.Duration != asr.Duration(pcm, sampleRate) {
		t.Fatalf("final events %+v", events)
	}
}

func TestPreviewReadyBytes(t *testing.T) {
	for _, seconds := range []int{8, 16, 24, 32, 40, 48, 56} {
		boundary := seconds * sampleRate * 2
		for _, extra := range []int{0, 1, 39 * 2, 40*2 - 1, 40 * 2, 41 * 2, previewChunkBytes - 1} {
			buffered := boundary + extra
			if got := previewReadyBytes(buffered, false); got != boundary {
				t.Fatalf("disabled: got %d bytes at %d, want %d", got, buffered, boundary)
			}
			want := boundary - previewChunkBytes
			if extra >= 40*2 {
				want = boundary + 40*2
			}
			if got := previewReadyBytes(buffered, true); got != want {
				t.Fatalf("enabled: got %d bytes at %d, want %d", got, buffered, want)
			}
		}
	}
}

// A quiet cut uses exactly the recorded PCM and starts a new encoder-window grid.
func TestLookaheadAfterQuietCut(t *testing.T) {
	t.Setenv("VOXT_PREVIEW_WINDOW_LOOKAHEAD", "1")
	f := newFake(t, omnitest.Opts{Text: "part{n}", RecordAudio: true}, func(c *Config) { c.Snapdragon = true })
	a := f.asr(t, ASRAccurate)
	a.spec.ASR.ChunkSeconds = 16
	a.spec.ASR.CutSearch, a.spec.ASR.CutWindow = 2*time.Second, 100*time.Millisecond
	st, err := a.Open(t.Context(), asr.StreamRequest{SessionID: "quiet", StreamingCacheMode: "enhanced"})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const cut = 15*sampleRate + sampleRate/20 // middle of the 100 ms silence
	pcm := make([]byte, (cut+8*sampleRate+40)*2)
	for i := 0; i < len(pcm)/2; i++ {
		if i < 15*sampleRate || i >= 15*sampleRate+sampleRate/10 {
			// A nonzero pattern also detects duplication or padding at the cut.
			binary.LittleEndian.PutUint16(pcm[i*2:], uint16(100+i%1024))
		}
	}
	sent := 0
	sendUntil := func(samples int) {
		t.Helper()
		if err := st.Send(pcm[sent : samples*2]); err != nil {
			t.Fatal(err)
		}
		sent = samples * 2
		select {
		case e := <-st.Events():
			if e.Kind != asr.EventPartial {
				t.Fatalf("expected partial, got %+v", e)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no partial")
		}
	}
	sendUntil(14 * sampleRate)
	sendUntil(16 * sampleRate) // seal immediately, even at an encoder boundary
	sendUntil(cut + 8*sampleRate + 39)
	sendUntil(cut + 8*sampleRate + 40)
	if err := st.Finish(); err != nil {
		t.Fatal(err)
	}
	events := drain(t, st)
	r := f.records("final")
	if len(events) != 1 || events[0].Kind != asr.EventFinal || events[0].Result.Duration != asr.Duration(pcm, sampleRate) || len(r) != 4 {
		t.Fatalf("got %d requests and final events %+v", len(r), events)
	}
	want := [][]byte{pcm[:2*14*sampleRate], pcm[:2*cut], pcm[2*cut : 2*(cut+6*sampleRate)], pcm[2*cut:]}
	for i := range want {
		got, err := base64.StdEncoding.DecodeString(r[i].Audio)
		if r[i].Fields["streaming_cache_mode"] != "basic" {
			t.Fatal("cache mode lost after segment rollover")
		}
		if err != nil || !bytes.Equal(got, want[i]) {
			t.Fatalf("step %d: PCM mismatch (%d vs %d bytes): %v", i, len(got), len(want[i]), err)
		}
	}
	if r[1].Fields["preview_final"] != "true" || r[2].Fields["preview_session"] != "quiet-1" || r[2].Fields["preview_step"] != "0" || r[2].Fields["previous_raw"] != "" {
		t.Fatal("quiet cut did not seal and reset the preview session")
	}
}

func TestCumulativeRecordingCacheModes(t *testing.T) {
	f := newFake(t, omnitest.Opts{Text: "step{n}"}, func(c *Config) { c.Snapdragon = true })
	a := f.asr(t, ASRAccurate)
	for i, mode := range []string{"off", "enhanced", "basic"} {
		t.Run(mode, func(t *testing.T) {
			if mode == "enhanced" {
				t.Setenv("VOXT_PREVIEW_WINDOW_LOOKAHEAD", "0")
			} else {
				t.Setenv("VOXT_PREVIEW_WINDOW_LOOKAHEAD", "1")
			}
			st, err := a.Open(t.Context(), asr.StreamRequest{SessionID: mode, StreamingCacheMode: mode})
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			if err = st.Send(make([]byte, (8*sampleRate+39)*2)); err != nil {
				t.Fatal(err)
			}
			select {
			case e := <-st.Events():
				if e.Kind != asr.EventPartial {
					t.Fatalf("missing live result: %+v", e)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for live text")
			}
			if err = st.Finish(); err != nil {
				t.Fatal(err)
			}
			events := drain(t, st)
			rs := f.records("final")
			if len(events) != 1 || events[0].Kind != asr.EventFinal || len(rs) != 2*(i+1) {
				t.Fatalf("%s: got %d requests and %+v", mode, len(rs), events)
			}
			current := rs[len(rs)-2:]
			wantMode := mode
			wantSamples := 8 * sampleRate
			if mode == "enhanced" {
				wantMode = "basic"
				wantSamples = 6 * sampleRate
			}
			if current[0].Samples != wantSamples || current[1].Samples != 8*sampleRate+39 {
				t.Fatalf("%s: got %d,%d samples", mode, current[0].Samples, current[1].Samples)
			}
			for step, r := range current {
				if r.Fields["streaming_cache_mode"] != wantMode || r.Fields["preview_session"] != mode || r.Fields["preview_step"] != itoa(step) {
					t.Fatalf("incorrect request fields: %+v", r.Fields)
				}
			}
		})
	}
}
