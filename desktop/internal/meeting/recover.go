package meeting

import (
	"context"
	"errors"
	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
	"os"
	"path/filepath"
	"time"

	"github.com/sgl-project/sglang-omni/Voxt/internal/store"
)

// Only new capture directories get this marker. Upgrades retain legacy meetings.
const pendingConsent = ".awaiting-save"

func (m *Manager) removeCapture(ctx context.Context, id string) error {
	dir := filepath.Join(m.cfg.Dir, id)
	// Remove the two possible recordings before the pending database row. A failure
	// leaves the marker and row available for a later recovery attempt.
	for _, name := range []string{"mic.wav", "system.wav"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := m.cfg.Store.DeleteMeeting(ctx, id); err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

// Recover marks unfinished meetings interrupted and repairs empty WAV headers.
func (m *Manager) Recover(ctx context.Context) ([]store.Meeting, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	list, err := m.cfg.Store.Unfinished(ctx)
	if err != nil {
		return nil, err
	}
	var out []store.Meeting
	for _, mt := range list {
		if mt.ID == m.id {
			continue // a new meeting can start while startup recovery is scheduled
		}
		dir := filepath.Join(m.cfg.Dir, mt.Audio)
		if settings.OfflineDesktop && mt.Audio == mt.ID && filepath.IsLocal(mt.ID) && filepath.Base(mt.ID) == mt.ID && mt.ID != "." && (mt.Status == store.MeetingRecording || mt.Status == store.MeetingAsking) {
			_, err := os.Stat(filepath.Join(dir, pendingConsent))
			switch {
			case err == nil:
				if err := m.removeCapture(ctx, mt.ID); err != nil {
					return nil, err
				}
				continue
			case !errors.Is(err, os.ErrNotExist):
				return nil, err
			}
		}
		for _, name := range []string{"mic.wav", "system.wav"} {
			path := filepath.Join(dir, name)
			if _, err := os.Stat(path); err == nil {
				_ = FixWAVHeader(path)
			}
		}
		mt.Status = store.MeetingInterrupted
		if mt.EndedAt.IsZero() {
			mt.EndedAt = m.now()
		}
		if err := m.cfg.Store.UpdateMeeting(ctx, mt); err != nil {
			return nil, err
		}
		out = append(out, mt)
	}
	return out, nil
}

func (m *Manager) now() time.Time {
	if m.cfg.Now != nil {
		return m.cfg.Now()
	}
	return time.Now()
}
