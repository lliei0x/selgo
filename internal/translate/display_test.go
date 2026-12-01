package translate

import (
	"strings"
	"testing"
)

func TestDisplayPOSKeepsUnknownSourceAndCopyConsistent(t *testing.T) {
	for _, tc := range []struct{ source, display string }{
		{"n.", "名词"}, {"adj.", "形容词"}, {"ADV.", "副词"},
		{"vt.", "及物动词"}, {"vi.", "不及物动词"}, {"vt. / vi.", "及物动词、不及物动词"},
		{"v. & n.", "动词、名词"}, {"prep.", "介词"}, {"int.", "感叹词"},
		{"未知标签", "未知标签"}, {"n. & unknown.", "n. & unknown."}, {"", ""},
	} {
		if got := DisplayPOS(tc.source); got != tc.display {
			t.Errorf("%q: got %q, want %q", tc.source, got, tc.display)
		}
	}
	r := Result{Dictionary: &Dictionary{Headword: "word", Groups: []SenseGroup{
		{POS: "n.", Meanings: []string{"一个释义", "另一释义"}},
		{POS: "unknown.", Meanings: []string{"未知词性的释义"}},
	}}}
	if got := r.CopyText(); got != "word\n名词 一个释义\n名词 另一释义\nunknown. 未知词性的释义" {
		t.Fatal(got)
	}
	if r.Dictionary.Groups[0].POS != "n." || r.Dictionary.Groups[1].POS != "unknown." {
		t.Fatal("display changed provider data")
	}
}

func TestValidationCountsCodepointsAndSeparatesInvalidText(t *testing.T) {
	if err := Validate(strings.Repeat("e\u0301", 1500)); err != nil {
		t.Fatal("3000 codepoints should be accepted", err)
	}
	if err := Validate(strings.Repeat("e\u0301", 1501)); err != ErrTooLong {
		t.Fatal("combining text must use the same limit as plain text", err)
	}
	if err := Validate(string([]byte{0xff})); err != ErrInvalidText {
		t.Fatal("invalid encoding should not be reported as excessive length", err)
	}
}
