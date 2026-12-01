//go:build windows || snapvoxt_policytest

package meeting_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sgl-project/sglang-omni/Voxt/internal/meeting"
	"github.com/sgl-project/sglang-omni/Voxt/internal/settings"
	"github.com/sgl-project/sglang-omni/Voxt/internal/store"
	"github.com/sgl-project/sglang-omni/Voxt/internal/store/sqlitestore"
)

func TestRC2MeetingConsent(t *testing.T) {
	for _, action := range []string{"save", "discard", "restart awaiting consent"} {
		t.Run(action, func(t *testing.T) {
			ctx := context.Background()
			dir := t.TempDir()
			db, err := sqlitestore.Open(ctx, filepath.Join(dir, "db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			cfg := meeting.Config{Store: db.Meetings(), Mic: newFakeAudio([]byte{1, 2}), Dir: filepath.Join(dir, "meetings"), Privacy: func() settings.Privacy { return settings.Privacy{KeepHistory: true} }}
			m := meeting.NewManager(cfg)
			id, err := m.Start(ctx, meeting.StartRequest{Mode: meeting.ModeMeeting})
			if err != nil {
				t.Fatal(err)
			}
			if m.Current().Mode != meeting.ModeRecording {
				t.Fatal("system audio enabled")
			}
			if err = m.SetMode(ctx, id, meeting.ModeSubtitles); err == nil {
				t.Fatal("switched to system audio")
			}
			if err = m.Finish(ctx, id); err != nil {
				t.Fatal(err)
			}
			if m.Current().State != meeting.StateAsking {
				t.Fatal("meeting saved without asking")
			}
			switch action {
			case "save":
				err = m.Save(ctx, id)
			case "discard":
				err = m.Discard(ctx, id)
			default:
				_, err = meeting.NewManager(cfg).Recover(ctx)
			}
			if err != nil {
				t.Fatal(err)
			}
			rows, err := cfg.Store.ListMeetings(ctx, store.MeetingQuery{})
			if err != nil {
				t.Fatal(err)
			}
			_, statErr := os.Stat(filepath.Join(cfg.Dir, id))
			if action == "save" {
				if len(rows) != 1 || rows[0].Status != store.MeetingDone || statErr != nil {
					t.Fatalf("explicit save: %v %v", rows, statErr)
				}
			} else if len(rows) != 0 || !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("unconfirmed meeting retained: %v %v", rows, statErr)
			}
		})
	}
}
