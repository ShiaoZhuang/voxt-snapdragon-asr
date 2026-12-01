package deliver

import (
	"context"
	"testing"

	"github.com/sgl-project/sglang-omni/Voxt/internal/helper/proto"
)

func TestEnterpriseOriginalTarget(t *testing.T) {
	for _, tc := range []struct {
		name          string
		start, finish int
		wantPaste     bool
	}{
		{"same application", 10, 10, true},
		{"changed application", 10, 20, false},
		{"unknown original application", 0, 20, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			io := &fakeIO{focus: []proto.FocusResult{{PID: tc.finish, Editable: true, Role: "AXTextArea"}}, paste: proto.PasteResult{Posted: true}}
			got := Insert(context.Background(), io, Request{Text: "test", Target: proto.App{PID: tc.start}})
			if got.Inserted != tc.wantPaste || (len(io.pasted) > 0) != tc.wantPaste || (!tc.wantPaste && got.Reason != ReasonNotFront) {
				t.Fatalf("inserted=%v reason=%v pastes=%d", got.Inserted, got.Reason, len(io.pasted))
			}
		})
	}
}
