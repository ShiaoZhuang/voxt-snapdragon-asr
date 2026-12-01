package omni

import (
	"cmp"
	"crypto/rand"
	"os"
	"time"

	"github.com/sgl-project/sglang-omni/Voxt/internal/asr"
)

// The Qwen streaming reference updates on two-second audio boundaries.
const previewChunkBytes = 2 * sampleRate * 2

// At the end of an eight-second encoder window, its last mel frame needs
// 40 more PCM16 samples. Keep the preceding two-second preview eligible
// until those samples have actually arrived from the microphone.
func previewReadyBytes(buffered int, lookahead bool) int {
	end := buffered / previewChunkBytes * previewChunkBytes
	const windowBytes = 8 * sampleRate * 2
	const lookaheadBytes = 40 * 2
	if lookahead && end > 0 && end%windowBytes == 0 {
		if buffered-end < lookaheadBytes {
			return end - previewChunkBytes
		}
		return end + lookaheadBytes
	}
	return end
}

type previewRequest struct {
	session  string
	step     int
	previous string
	final    bool
}

type previewMetadata struct {
	StreamingCacheMode           string `json:"streaming_cache_mode"`
	IncrementalMelUsed           bool   `json:"incremental_mel_used"`
	IncrementalMelVerified       bool   `json:"incremental_mel_verified"`
	IncrementalMelFallback       bool   `json:"incremental_mel_fallback"`
	IncrementalMelReusedFrames   int    `json:"incremental_mel_reused_frames"`
	IncrementalMelComputedFrames int    `json:"incremental_mel_computed_frames"`
	IncrementalMelUS             int64  `json:"incremental_mel_us"`

	Raw                   *string `json:"preview_raw"`
	InputPrepareMS        float64 `json:"input_prepare_ms"`
	AudioEncoderUS        int64   `json:"audio_encoder_us"`
	PrefillOtherMS        float64 `json:"prefill_other_ms"`
	SlotGenerationMS      float64 `json:"slot_generation_ms"`
	PromptPositions       int     `json:"prompt_positions"`
	PromptCachedPositions int     `json:"prompt_cached_positions"`
	PreviousTokens        int     `json:"previous_token_count"`
	PrefixTokens          int     `json:"prefix_token_count"`
	EncoderCacheHits      int     `json:"encoder_cache_hits"`
	EncoderCacheMisses    int     `json:"encoder_cache_misses"`
}

// A single worker owns the last successful hypothesis. A one-element wake
// channel and the append-only recording coalesce late microphone updates
// without dropping audio or queuing obsolete transcripts.
func (s *live) cumulativePreview() {
	id := s.req.SessionID
	if id == "" {
		id = rand.Text()
	}
	next := previewRequest{session: id}
	var result finalResult
	covered, attempted := 0, 0
	segment, consumed := 0, 0
	var committed []string
	tuning := s.a.spec.ASR
	limit := int(tuning.ChunkSeconds*sampleRate) * 2
	language := s.language
	mode := s.req.StreamingCacheMode
	// Enhanced schedules previews after complete encoder windows. The basic
	// server mode enables both model caches and computes the full Mel once.
	backendMode := mode
	if mode == "enhanced" {
		backendMode = "basic"
	}
	lookahead := mode == "enhanced" || (mode == "" && os.Getenv("VOXT_PREVIEW_WINDOW_LOOKAHEAD") == "1")
	for {
		select {
		case <-s.ctx.Done():
			s.end(asr.Event{Kind: asr.EventError, Err: asr.NetError(s.ctx, Provider, s.ctx.Err())})
			return
		case <-s.tick:
		}
		s.mu.Lock()
		pcm, finished := s.audio, s.finished
		s.mu.Unlock()
		// A failed request is retried when another whole chunk arrives, or
		// immediately on Finish, even if its quiet boundary stays the same.
		seal := len(pcm) > limit || len(pcm) == limit && !finished
		available := previewReadyBytes(len(pcm), lookahead)
		if seal && lookahead {
			// A quiet cut ends this segment; it needs no future microphone input.
			available = max(available, limit)
		}
		if !finished && available <= attempted {
			continue
		}
		attempted = available
		// Finish a bounded segment at a quiet point before the next segment.
		// Never cut behind an already decoded prefix. Even a cold model that
		// gets the entire recording at once processes it in bounded windows.
		if seal {
			from := max(covered/2, limit/2-samplesOf(tuning.CutSearch))
			window := samplesOf(tuning.CutWindow)
			cut := limit / 2
			if cut-from > window {
				cut = quietest(pcm, from, cut, window)
			}
			pcm = pcm[:cut*2]
		} else if !finished {
			pcm = pcm[:available]
		}
		if len(pcm) > covered {
			next.final = finished || seal
			duration := asr.Duration(pcm, sampleRate)
			request := finalRequest{pcm: pcm, language: language, context: s.bias.context,
				maxTokens: s.a.spec.ASR.tokenBudget(duration), layout: s.a.spec.ASR.AudioLayout,
				cacheMode: backendMode, cumulative: &next, preview: !finished}
			started := time.Now()
			r, err := transcribe(s.ctx, s.l, request, s.a.rt.cfg.StallTimeout)
			if err == nil && r.previewMeta.Raw == nil {
				err = &asr.Error{Kind: asr.KindProtocol, Provider: Provider, Detail: "the local server did not return streaming preview state"}
			}
			if err == nil && r.length {
				err = &asr.Error{Kind: asr.KindServer, Provider: Provider, Detail: "streaming decode reached the token limit", Retryable: true}
			}
			if err != nil {
				if finished || s.ctx.Err() != nil {
					s.end(asr.Event{Kind: asr.EventError, Err: err})
					return
				}
				s.a.rt.logf("warning", "stream session=%s step=%d preview failed: %v", id, next.step, err)
				continue // the next update retries from the last successful hypothesis
			}
			m := r.previewMeta
			s.a.rt.logf("info", "stream session=%s step=%d final=%t audio_ms=%d request_ms=%d input_prepare_ms=%.2f audio_encoder_us=%d prefill_other_ms=%.2f slot_generation_ms=%.2f prompt_positions=%d prompt_cached_positions=%d generated_token_count=%d previous_token_count=%d prefix_token_count=%d encoder_cache_hits=%d encoder_cache_misses=%d segment=%d offset_ms=%d requested_cache_mode=%s streaming_cache_mode=%s incremental_mel_used=%t incremental_mel_verified=%t incremental_mel_fallback=%t incremental_mel_reused_frames=%d incremental_mel_computed_frames=%d incremental_mel_us=%d",
				id, next.step, finished && !seal, duration.Milliseconds(), time.Since(started).Milliseconds(), m.InputPrepareMS,
				m.AudioEncoderUS, m.PrefillOtherMS, m.SlotGenerationMS, m.PromptPositions, m.PromptCachedPositions,
				r.tokens, m.PreviousTokens, m.PrefixTokens, m.EncoderCacheHits, m.EncoderCacheMisses, segment, int64(consumed)*1000/(sampleRate*2),
				mode, m.StreamingCacheMode, m.IncrementalMelUsed, m.IncrementalMelVerified, m.IncrementalMelFallback, m.IncrementalMelReusedFrames, m.IncrementalMelComputedFrames, m.IncrementalMelUS)
			covered, result = len(pcm), r
			next.previous = *m.Raw
			next.step++
			s.mu.Lock()
			if !s.finished {
				s.previewed = consumed + covered
				old := s.asm.text()
				text, _ := s.asm.apply(0, 0, joinParts(append(committed, result.text)), false)
				if text != old {
					s.emit(asr.Event{Kind: asr.EventPartial, Text: text})
				}
			}
			s.mu.Unlock()
		}
		if seal {
			committed = append(committed, result.text)
			consumed += len(pcm)
			language = cmp.Or(language, result.language)
			segment++
			next = previewRequest{session: id + "-" + itoa(segment)}
			covered, attempted, result = 0, 0, finalResult{}
			s.mu.Lock()
			s.audio = s.audio[len(pcm):]
			select {
			case s.tick <- struct{}{}:
			default:
			}
			s.mu.Unlock()
			continue
		}
		if finished {
			res := asr.Result{Text: joinParts(append(committed, result.text)), Lang: cmp.Or(result.language, language),
				Duration: time.Duration((consumed+len(pcm))/2) * time.Second / sampleRate, Model: s.a.spec.ID}
			s.end(asr.Event{Kind: asr.EventFinal, Text: res.Text, Result: res})
			return
		}
	}
}
