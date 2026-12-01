package platform

import (
	"strings"
	"testing"
	"unicode/utf16"

	"selgo/internal/translate"
)

func TestCFTextPreservesCompleteSelection(t *testing.T) {
	for _, source := range []string{"", "hello\x00world", "\x00hello", "hello\x00", "中文𠮷", strings.Repeat("𠮷", 3000), strings.Repeat("𠮷", 3001), "a\x00" + strings.Repeat("x", 3000)} {
		length := int64(len(utf16.Encode([]rune(source))))
		got, err := readCFText(length, func(buffer []byte) (int64, int64) { copy(buffer, source); return length, int64(len(source)) })
		if err != nil || got != source {
			t.Fatal("selection was truncated or changed", len(source), err)
		}
		if translate.Validate(got) != translate.Validate(source) {
			t.Fatal("conversion changed input bounds")
		}
	}
}

func TestCFTextRejectsPartialOrInvalidConversion(t *testing.T) {
	for _, counts := range [][2]int64{{2, 3}, {3, -1}, {3, 0}, {3, 13}} {
		text, err := readCFText(3, func(buffer []byte) (int64, int64) { copy(buffer, "abc"); return counts[0], counts[1] })
		if text != "" || err != ErrIncompleteSelection {
			t.Fatal("partial conversion exposed a usable prefix", counts, text, err)
		}
	}
	if _, err := readCFText(-1, func([]byte) (int64, int64) { t.Fatal("invalid length was read"); return 0, 0 }); err != ErrIncompleteSelection {
		t.Fatal(err)
	}
	text, err := readCFText(16385, func([]byte) (int64, int64) { t.Fatal("unbounded native text was read"); return 0, 0 })
	if err != nil || translate.Validate(text) != translate.ErrTooLong {
		t.Fatal("oversized selection lost its existing limit feedback")
	}
}
