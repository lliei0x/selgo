package translate

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func checkCacheStorage(t *testing.T, s *Session, backing []cacheEntry) {
	t.Helper()
	bytes := 0
	for _, entry := range s.cache {
		bytes += len(entry.key) + len(entry.data)
	}
	if bytes != s.bytes || bytes > 4<<20 || len(s.cache) > 64 {
		t.Fatalf("cache entries=%d, recorded=%d, actual=%d", len(s.cache), s.bytes, bytes)
	}
	start := -1
	for i := range backing {
		if len(s.cache) > 0 && &backing[i] == &s.cache[0] {
			start = i
			break
		}
	}
	if start < 0 {
		return
	}
	for i, entry := range backing {
		if i >= start && i < start+len(s.cache) {
			continue
		}
		if entry.key != "" || entry.data != nil || !entry.expires.IsZero() {
			t.Fatalf("retired slot %d still retains a response", i)
		}
	}
}

func TestCacheEvictionReleasesRetainedResponses(t *testing.T) {
	for _, byBytes := range []bool{false, true} {
		t.Run(fmt.Sprintf("byte-budget-%t", byBytes), func(t *testing.T) {
			s := NewSession(nil)
			s.cache = make([]cacheEntry, 0, 65)
			count, textSize, nextSize := 64, 10, 10
			if byBytes {
				count, textSize, nextSize = 5, 700000, 1200000
			}
			for i := 0; i < count; i++ {
				s.put(fmt.Sprint(i), Result{Kind: TranslationKind, Text: strings.Repeat("x", textSize)})
			}
			backing := s.cache[:cap(s.cache)]
			s.put("new", Result{Kind: TranslationKind, Text: strings.Repeat("y", nextSize)})
			checkCacheStorage(t, s, backing)
			if _, hit := s.get("0"); hit {
				t.Fatal("least recently used response survived eviction")
			}
			if _, hit := s.get("new"); !hit {
				t.Fatal("new response was not retained")
			}
		})
	}
}

func TestCacheExpiredAndReplacedResponsesReleaseTail(t *testing.T) {
	for _, replace := range []bool{false, true} {
		t.Run(fmt.Sprintf("replace-%t", replace), func(t *testing.T) {
			s := NewSession(nil)
			for _, key := range []string{"first", "second", "third"} {
				s.put(key, Result{Kind: TranslationKind, Text: "old " + key})
			}
			backing := s.cache[:cap(s.cache)]
			key, keep := "new", "first"
			if replace {
				s.cache[0].expires = time.Now().Add(-time.Second)
				key, keep = "third", "second"
			} else {
				s.cache[1].expires = time.Now().Add(-time.Second)
				s.cache[2].expires = time.Now().Add(-time.Second)
				if _, hit := s.get("second"); hit {
					t.Fatal("expired response was returned")
				}
			}
			s.put(key, Result{Kind: TranslationKind, Text: "replacement"})
			checkCacheStorage(t, s, backing)
			if len(s.cache) != 2 || s.cache[0].key != keep || s.cache[1].key != key {
				t.Fatal("filter or replacement changed retained order")
			}
			if got, hit := s.get(key); !hit || got.Text != "replacement" {
				t.Fatal("replacement was not returned")
			}
		})
	}
}

func TestCacheHitsPreserveLRUOrder(t *testing.T) {
	s := NewSession(nil)
	for i := 0; i < 64; i++ {
		s.put(fmt.Sprint(i), Result{Kind: TranslationKind, Text: fmt.Sprint(i)})
	}
	for _, key := range []string{"0", "32", "32"} {
		var want []string
		for _, entry := range s.cache {
			if entry.key != key {
				want = append(want, entry.key)
			}
		}
		want = append(want, key)
		if result, hit := s.get(key); !hit || result.Text != key {
			t.Fatal("cache hit lost its result", key)
		}
		for i, entry := range s.cache {
			if entry.key != want[i] {
				t.Fatal("cache hit changed the relative order of other entries")
			}
		}
	}
	s.put("new", Result{Kind: TranslationKind, Text: "new"})
	if _, hit := s.get("1"); hit {
		t.Fatal("cache evicted an item other than the least recently used")
	}
	for _, key := range []string{"0", "32", "new"} {
		if _, hit := s.get(key); !hit {
			t.Fatal("recently used result was evicted", key)
		}
	}
}
