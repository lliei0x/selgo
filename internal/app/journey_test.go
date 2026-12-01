package app

import (
	"context"
	"errors"
	"runtime"
	"testing"

	"selgo/internal/platform"
	"selgo/internal/translate"

	"github.com/egoist/mygo/ui"
)

func TestSelectionFailuresUseCardMessages(t *testing.T) {
	permission := "无法读取此窗口中的文字，请在非管理员窗口中重试。"
	if runtime.GOOS == "darwin" {
		permission = "请在系统设置的辅助功能中允许 selgo 读取选中文字。"
	}
	for _, tc := range []struct {
		err  error
		want string
	}{
		{platform.ErrNoSelection, "未读取到选中文字"},
		{platform.ErrPermission, permission},
		{platform.ErrTimeout, "读取文字超时，请重新选词。"},
		{platform.ErrOwnWindow, "请在其他应用中选择文字。"},
		{platform.ErrUnsupported, "无法读取这个应用中选中的文字。"},
		{platform.ErrIncompleteSelection, platform.ErrIncompleteSelection.Error()},
		{errors.New("unexpected"), "暂时无法读取所选文字。"},
	} {
		if got := selectionMessage(tc.err); got != tc.want {
			t.Fatalf("selection message for %v: got %q, want %q", tc.err, got, tc.want)
		}
	}
}

type journeyTranslator struct{}

func (journeyTranslator) Translate(ctx context.Context, _ translate.Mode, _ string) (translate.Result, error) {
	<-ctx.Done()
	return translate.Result{}, ctx.Err()
}

func TestInputEditClearsSelectionRecoveryHint(t *testing.T) {
	for _, composing := range []bool{false, true} {
		name := "typing"
		if composing {
			name = "composition"
		}
		t.Run(name, func(t *testing.T) {
			const hint = "还没有选中文字。"
			q := &queryWindow{app: testApp(), mode: translate.Input, hint: hint, page: newPage(1, ""), session: translate.NewSession(journeyTranslator{})}
			defer q.dispose()
			tt := ui.NewTester(q.view, 460, 540)
			if !tt.HasText(hint) {
				t.Fatal("initial selection recovery reason is missing")
			}
			q.text, q.composing = "新的输入", composing
			q.inputChanged()
			if q.hint != "" || q.lastInput != q.text || q.page.Query != q.text {
				t.Fatal("editing kept the old selection failure or lost the new input")
			}
			tt.Frame()
			if tt.HasText(hint) {
				t.Fatal("selection failure remained visible after switching to input")
			}
		})
	}
}
