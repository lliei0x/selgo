package translate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(body string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}
}

const dictionarySample = `{"ec":{"exam_type":["CET4"],"word":[{"return-phrase":{"l":{"i":"hello"}},"ukphone":"həˈləʊ","ukspeech":"hello&type=1","trs":[{"tr":[{"l":{"i":["int. 你好；喂"]}}]},{"tr":[{"l":{"i":["n. 招呼","n. 问候"]}}]}],"wfs":[{"wf":{"name":"复数","value":"hellos"}}]}]},"rel_word":{"rels":[{"rel":{"words":[{"word":"greeting","tran":"问候"}]}}]}}`
const microsoftSample = `[{"detectedLanguage":{"language":"en","score":1},"translations":[{"text":"你好","to":"zh-Hans"}]}]`

func TestDictionaryCompleteAndCopy(t *testing.T) {
	s := NewServiceWithTransport(roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "dict.youdao.com" {
			t.Error("unexpected fallback")
		}
		return response(dictionarySample), nil
	}))
	r, err := s.Translate(context.Background(), Selection, "hello")
	if err != nil {
		t.Fatal(err)
	}
	if r.Kind != DictionaryKind || len(r.Dictionary.Groups) != 2 || len(r.Dictionary.Groups[1].Meanings) != 2 || len(r.Dictionary.Related) != 1 || len(r.Dictionary.Forms) != 1 {
		t.Fatalf("incomplete parse: %+v", r.Dictionary)
	}
	if r.CopyText() != "hello\n感叹词 你好；喂\n名词 招呼\n名词 问候" {
		t.Fatal(r.CopyText())
	}
	if r.Dictionary.USAudio != "" || !strings.HasSuffix(r.Dictionary.UKAudio, "hello&type=1") {
		t.Fatal("optional phonetics")
	}
}
func TestMissingDictionaryFallsBackAndCancellationDoesNot(t *testing.T) {
	for _, body := range []string{`{}`, `{"ec":{"word":[{"return-phrase":"x"}]}}`, `broken`} {
		calls := 0
		s := NewServiceWithTransport(roundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.Host == "dict.youdao.com" {
				return response(body), nil
			}
			if r.URL.Query().Get("from") != "en" || r.URL.Query().Get("to") != "zh-Hans" {
				t.Error("wrong fallback direction")
			}
			return response(microsoftSample), nil
		}))
		result, err := s.Translate(context.Background(), Selection, "hello")
		if err != nil || calls != 2 || result.Kind != TranslationKind {
			t.Fatal(body, calls, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	s := NewServiceWithTransport(roundTrip(func(*http.Request) (*http.Response, error) { calls++; cancel(); return nil, context.Canceled }))
	_, err := s.Translate(ctx, Selection, "hello")
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatal(err, calls)
	}
}
func TestTranslationDirectionAndResult(t *testing.T) {
	for _, tc := range []struct {
		text            string
		mode            Mode
		to, from, reply string
	}{
		{"New York", Selection, "zh-Hans", "en", "纽约"},
		{"请 review 这个 PR", Selection, "en", "zh-Hans", "Please review this PR."},
		{"请在周五前 review this pull request。", Selection, "en", "zh-Hans", "Please review this pull request by Friday."},
		{"请去公园。", Selection, "en", "", "Please go to the park."},
		{"  Hello world\n", Input, "zh-Hans", "", "你好，世界"},
		{"hello", Input, "zh-Hans", "", "你好"},
		{"请 review 这个 PR", Input, "en", "", "Please review this PR."},
		{"你好", Input, "en", "", "Hello"},
	} {
		t.Run(string(tc.mode)+"/"+tc.text, func(t *testing.T) {
			calls := 0
			s := NewServiceWithTransport(roundTrip(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Host != "edge.microsoft.com" || r.URL.Query().Get("to") != tc.to || r.URL.Query().Get("from") != tc.from {
					t.Errorf("incorrect route: %s %v", r.URL.Host, r.URL.Query())
				}
				return response(fmt.Sprintf(`[{"detectedLanguage":{"language":"en","score":1},"translations":[{"text":%q,"to":%q}]}]`, tc.reply, tc.to)), nil
			}))
			defer s.Close()
			r, err := s.Translate(context.Background(), tc.mode, tc.text)
			if err != nil || calls != 1 || r.Text != tc.reply || r.CopyText() != tc.reply {
				t.Fatalf("unexpected translation %q (%d requests): %v", r.Text, calls, err)
			}
		})
	}
}
func TestBoundsURLAndRedactedErrors(t *testing.T) {
	if Validate(strings.Repeat("𠮷", 3000)) != nil || Validate(strings.Repeat("x", 3001)) != ErrTooLong {
		t.Fatal("rune bound")
	}
	for _, raw := range []string{"http://dict.youdao.com/jsonapi", "https://dict.youdao.com.evil.test/jsonapi", "https://dict.youdao.com:444/jsonapi", "https://user@dict.youdao.com/jsonapi", "https://edge.microsoft.com/other"} {
		if validURL(raw, false) {
			t.Fatal(raw)
		}
	}
	secret := "private test phrase"
	s := NewServiceWithTransport(roundTrip(func(*http.Request) (*http.Response, error) {
		return nil, &url.Error{Op: "Get", URL: "https://example.test/?q=" + secret, Err: errors.New("offline")}
	}))
	_, err := s.Translate(context.Background(), Input, secret)
	if err != ErrNetwork || strings.Contains(err.Error(), secret) {
		t.Fatal("unsafe error", err)
	}
	for _, text := range []string{"can't", "mother-in-law", "HELLO"} {
		if !IsWord(text) {
			t.Fatal(text)
		}
	}
	for _, text := range []string{"hello!", "foo_bar", "https://example.org", "New York"} {
		if IsWord(text) {
			t.Fatal(text)
		}
	}
}

type blockingTranslator struct {
	started chan string
	release map[string]chan struct{}
	mu      sync.Mutex
	calls   int
}

func (b *blockingTranslator) Translate(_ context.Context, _ Mode, text string) (Result, error) {
	b.mu.Lock()
	b.calls++
	b.mu.Unlock()
	b.started <- text
	<-b.release[text]
	return Result{Kind: TranslationKind, Text: text}, nil
}
func TestSessionRejectsOldAndClearsCache(t *testing.T) {
	b := &blockingTranslator{started: make(chan string, 4), release: map[string]chan struct{}{"old": make(chan struct{}), "new": make(chan struct{})}}
	s := NewSession(b)
	delivered := make(chan string, 4)
	deliver := func(id uint64, r Result, _ error) {
		if s.Valid(id) {
			delivered <- r.Text
		}
	}
	s.Request(Input, "old", 0, deliver)
	<-b.started
	s.Request(Input, "new", 0, deliver)
	<-b.started
	close(b.release["new"])
	select {
	case got := <-delivered:
		if got != "new" {
			t.Fatal(got)
		}
	case <-time.After(time.Second):
		t.Fatal("no result")
	}
	close(b.release["old"])
	s.Request(Input, "new", 0, deliver)
	select {
	case got := <-delivered:
		if got != "new" {
			t.Fatal(got)
		}
	case <-time.After(time.Second):
		t.Fatal("cache miss")
	}
	s.Close()
	if s.Valid(0) || len(s.cache) != 0 || s.bytes != 0 {
		t.Fatal("session retained cache")
	}
	select {
	case got := <-delivered:
		t.Fatal("stale result", got)
	case <-time.After(30 * time.Millisecond):
	}
}
func TestCacheBudgetAndCopyIsolation(t *testing.T) {
	s := NewSession(nil)
	for i := 0; i < 80; i++ {
		s.put(strings.Repeat("x", i+1), Result{Kind: TranslationKind, Text: strings.Repeat("a", 100000)})
	}
	if len(s.cache) > 64 || s.bytes > 4<<20 {
		t.Fatal("cache over budget")
	}
	s.put("dict", Result{Dictionary: &Dictionary{Headword: "hello", Groups: []SenseGroup{{POS: "n.", Meanings: []string{"one"}}}}})
	r, _ := s.get("dict")
	r.Dictionary.Groups[0].Meanings[0] = "changed"
	again, _ := s.get("dict")
	if again.Dictionary.Groups[0].Meanings[0] != "one" {
		t.Fatal("cache mutated")
	}
}
