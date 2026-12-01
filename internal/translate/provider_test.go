package translate

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestProviderRequestEncoding(t *testing.T) {
	text := "a+b & 空格/𠮷?=\"\n"
	for _, p := range []provider{youdao, microsoft} {
		t.Run(string(p), func(t *testing.T) {
			r, err := p.request(context.Background(), requestInput{Text: text, From: "en", To: "zh-Hans"})
			if err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(r.URL)
			if err != nil || !validURL(r.URL, false) {
				t.Fatal("invalid provider URL")
			}
			if p == youdao {
				if r.Method != "GET" || u.Query().Get("q") != text || len(u.Query()) != 1 || r.Body != "" {
					t.Fatal("dictionary query did not round-trip")
				}
			} else {
				var body []string
				if err := json.Unmarshal([]byte(r.Body), &body); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(body, []string{text}) || r.Method != "POST" || r.Headers["Content-Type"] != "application/json" || u.Query().Get("from") != "en" || u.Query().Get("to") != "zh-Hans" || u.Query().Get("isEnterpriseClient") != "false" {
					t.Fatal("translation request changed")
				}
				auto, err := p.request(context.Background(), requestInput{Text: text, To: "en"})
				if err != nil || strings.Contains(auto.URL, "from=") {
					t.Fatal("source auto-detection disabled")
				}
			}
		})
	}
}

func TestDictionaryNestedSensesAndOptionalFields(t *testing.T) {
	data := `{"ec":{"word":[
		{"return-phrase":{"l":{"i":[" test", "word "]}},"ukphone":42,"usphone":"us","ukspeech":"a+b word&type=1&ignored=yes","usspeech":"word&type=2","trs":[{"tr":[{"l":["n. first",{"i":["v. & n. mixed",["n. second"]]}," unlabelled ",null,4," "]}]}],"wfs":[{"wf":{"value":"words"}},{"wf":{"value":12}}]},
		{"return-phrase":"ignored","ukphone":"uk","trs":[{"tr":[{"l":{"i":"adj. last"}}]}]}
	],"exam_type":["CET4",null,2,"考研"]},"syno":{"synos":[{"syno":{"tran":"similar","ws":[{"w":"first synonym"},"second",null," ",{"w":2}]}},{"syno":{"ws":["second"]}}]},"rel_word":{"rels":[{"rel":{"words":[{"word":"related","tran":"relation"},{"word":"bare","tran":123},{"word":42}]}}]}}`
	r, err := youdao.result(context.Background(), []byte(data), "zh-Hans")
	if err != nil {
		t.Fatal(err)
	}
	d := r.Dictionary
	if r.Kind != DictionaryKind || r.Source != "有道词典" || d == nil {
		t.Fatal("missing dictionary")
	}
	want := []SenseGroup{{POS: "n.", Meanings: []string{"first", "second"}}, {POS: "v. & n.", Meanings: []string{"mixed"}}, {POS: "释义", Meanings: []string{"unlabelled"}}, {POS: "adj.", Meanings: []string{"last"}}}
	if d.Headword != "testword" || d.UK != "uk" || d.US != "us" || !reflect.DeepEqual(d.Groups, want) {
		t.Fatalf("lost headword, phonetics or senses: %+v", d)
	}
	if !reflect.DeepEqual(d.Tags, []string{"CET4", "考研"}) || !reflect.DeepEqual(d.Forms, []WordForm{{Name: "词形", Word: "words"}}) || !reflect.DeepEqual(d.Related, []RelatedWord{{Word: "related", Meaning: "relation"}, {Word: "bare"}}) {
		t.Fatal("optional fields changed")
	}
	if !reflect.DeepEqual(d.Synonyms, []RelatedWord{{Word: "first synonym", Meaning: "similar"}, {Word: "second", Meaning: "similar"}}) {
		t.Fatal("synonym phrases, order or deduplication changed", d.Synonyms)
	}
	voice, err := url.Parse(d.UKAudio)
	if err != nil || !validURL(d.UKAudio, true) || voice.Query().Get("audio") != "a+b word" || voice.Query().Get("type") != "1" || len(voice.Query()) != 2 || !strings.HasSuffix(d.USAudio, "type=2") {
		t.Fatal("unsafe or incorrect audio URL")
	}
	if r.CopyText() != "testword\n名词 first\n名词 second\n动词、名词 mixed\n释义 unlabelled\n形容词 last" {
		t.Fatal("copy omitted senses")
	}
}

func TestDictionaryMinimalAndNotFound(t *testing.T) {
	r, err := youdao.result(context.Background(), []byte(`{"ec":{"word":[{"return-phrase":"word","trs":[{"tr":[{"l":"n. meaning"}]}],"ukphone":{},"wfs":{}}],"exam_type":{}}}`), "zh-Hans")
	if err != nil || r.Kind != DictionaryKind || r.Dictionary.UK != "" || len(r.Dictionary.Forms) != 0 {
		t.Fatal("invalid optional fields discarded valid word", err)
	}
	for _, data := range []string{`null`, `{}`, `{"ec":{"word":{}}}`, `{"ec":{"word":[{"return-phrase":"word"}]}}`, `{"ec":{"word":[{"trs":[{"tr":[{"l":"n. meaning"}]}]}]}}`} {
		r, err := youdao.result(context.Background(), []byte(data), "zh-Hans")
		if err != nil || r.Kind != NotFoundKind || r.Dictionary != nil {
			t.Fatal("invalid dictionary accepted", data, err)
		}
	}
}

func TestMicrosoftDetectionValidation(t *testing.T) {
	for _, detection := range []string{`null`, `{}`, `{"language":42,"score":1}`, `{"language":"en"}`, `{"language":"en","score":null}`, `{"language":"en","score":"1"}`, `{"language":"en","score":-1}`, `{"language":"en","score":1.01}`, `{"language":"en","score":0.95}`} {
		r, err := microsoft.result(context.Background(), []byte(`[{"translations":[{"text":"  translated\n"}],"detectedLanguage":`+detection+`}]`), "zh-Hans")
		if err != nil || r.Kind != TranslationKind || r.Source != "微软翻译（Edge 接口）" || r.Text != "  translated\n" {
			t.Fatal("valid translation discarded", err)
		}
		validScore := detection == `{"language":"en","score":0.95}`
		if (r.Detected != nil && r.Detected.Score != nil) != validScore {
			t.Fatal("invalid confidence accepted", detection)
		}
		if validScore && *r.Detected.Score != 0.95 {
			t.Fatal("confidence changed")
		}
	}
	for _, data := range []string{`null`, `{}`, `[]`, `[{},{}]`, `[null]`, `[{}]`, `[{"translations":{}}]`, `[{"translations":[]}]`, `[{"translations":[{"text":1}]}]`, `[{"translations":[{"text":" \n"}]}]`} {
		if _, err := microsoft.result(context.Background(), []byte(data), "zh-Hans"); err != ErrResponse {
			t.Fatal("invalid translation accepted", data, err)
		}
	}
}

func TestProviderCancellationAndInvalidJSON(t *testing.T) {
	for _, p := range []provider{youdao, microsoft} {
		for _, data := range []string{"", "broken", "{} {}", strings.Repeat(" ", maxResponseBytes+1)} {
			if _, err := p.result(context.Background(), []byte(data), "zh-Hans"); err != ErrResponse {
				t.Fatal("invalid JSON accepted", p, err)
			}
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := p.request(ctx, requestInput{Text: "word", To: "en"}); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		if _, err := p.result(ctx, []byte(dictionarySample), "zh-Hans"); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		if _, err := p.result(ctx, []byte(dictionarySample), "zh-Hans"); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
		cancel()
	}
	calls := 0
	s := NewServiceWithTransport(roundTrip(func(*http.Request) (*http.Response, error) { calls++; return response(dictionarySample), nil }))
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Translate(ctx, Selection, "word"); !errors.Is(err, context.Canceled) || calls != 0 {
		t.Fatal("cancelled query sent HTTP or fell back", err, calls)
	}
}

func TestDictionaryTimeoutAndMicrosoftParseFailure(t *testing.T) {
	calls := 0
	s := NewServiceWithTransport(roundTrip(func(*http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return nil, context.DeadlineExceeded
		}
		return response(`[{"translations":[]}]`), nil
	}))
	defer s.Close()
	if _, err := s.Translate(context.Background(), Selection, "word"); err != ErrResponse || calls != 2 {
		t.Fatal("timeout fallback or error reporting changed", err, calls)
	}
}

func FuzzProviderResponse(f *testing.F) {
	for _, seed := range []string{dictionarySample, microsoftSample, `null`, `{}`, `[]`, `{"ec":{"word":[null]}}`} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > maxResponseBytes {
			t.Skip()
		}
		for _, p := range []provider{youdao, microsoft} {
			r, err := p.result(context.Background(), data, "zh-Hans")
			if err != nil {
				continue
			}
			if r.Kind == DictionaryKind && (r.Dictionary == nil || r.Dictionary.Headword == "" || len(r.Dictionary.Groups) == 0) {
				t.Fatal("incomplete dictionary accepted")
			}
			if r.Kind == TranslationKind && strings.TrimSpace(r.Text) == "" {
				t.Fatal("empty translation accepted")
			}
			_ = r.CopyText()
		}
	})
}
