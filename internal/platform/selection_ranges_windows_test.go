//go:build windows

package platform

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestSelectionRangesNeverTranslatePartialText(t *testing.T) {
	for _, count := range []int32{1, 64, 65} {
		calls := 0
		text, _, err := readSelectionRanges(count, func(i int32) (string, Rect, error) {
			calls++
			return fmt.Sprint(i), Rect{Width: 10, Height: 10}, nil
		})
		if count > 64 {
			if !errors.Is(err, ErrIncompleteSelection) || text != "" || calls != 0 {
				t.Fatal("excess ranges produced a partial translation", text, err, calls)
			}
		} else if err != nil || len(strings.Split(text, "\n")) != int(count) {
			t.Fatal("valid ranges were omitted", text, err)
		}
	}
	text, bounds, err := readSelectionRanges(3, func(i int32) (string, Rect, error) {
		if i == 1 {
			return "", Rect{}, errors.New("unreadable range")
		}
		return "public sample", Rect{Width: 10, Height: 10}, nil
	})
	if !errors.Is(err, ErrIncompleteSelection) || text != "" || bounds != (Rect{}) {
		t.Fatal("a failed range left partial text usable", text, bounds, err)
	}
	text, _, err = readSelectionRanges(2, func(i int32) (string, Rect, error) {
		if i == 0 {
			return "", Rect{}, nil
		}
		return "complete sample", Rect{}, nil
	})
	if err != nil || text != "complete sample" {
		t.Fatal("an empty caret range was confused with a failed read", text, err)
	}
}

func TestSelectionRangesPreserveWhitespace(t *testing.T) {
	ranges := []string{"first", " \t", "", "second"}
	read := func(i int32) (string, Rect, error) { return ranges[i], Rect{}, nil }
	text, _, err := readSelectionRanges(int32(len(ranges)), read)
	if err != nil || text != "first\n \t\nsecond" {
		t.Fatalf("selected text = %q, err = %v", text, err)
	}
	ranges = []string{" ", "\t"}
	if text, _, err := readSelectionRanges(int32(len(ranges)), read); text != "" || !errors.Is(err, ErrNoSelection) {
		t.Fatalf("blank selection = %q, err = %v", text, err)
	}
}
