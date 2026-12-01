package translate

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func BenchmarkProvider(b *testing.B) {
	for _, name := range []string{"youdao", "microsoft"} {
		p := provider(name)
		b.Run(name+"/request", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := p.request(context.Background(), requestInput{Text: "hello", To: "en"}); err != nil {
					b.Fatal(err)
				}
			}
		})
		body := dictionarySample
		if name == "microsoft" {
			body = microsoftSample
		}
		data := []byte(body)
		b.Run(name+"/parse", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := p.result(context.Background(), data, "zh-Hans"); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkRoute(b *testing.B) {
	for _, tc := range []struct {
		name, text string
		mode       Mode
		missing    bool
	}{
		{"dictionary", "hello", Selection, false},
		{"fallback", "missing", Selection, true},
		{"input_3000", strings.Repeat("译", 3000), Input, false},
	} {
		b.Run(tc.name, func(b *testing.B) {
			s := NewServiceWithTransport(roundTrip(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host == "dict.youdao.com" {
					if tc.missing {
						return response(`{}`), nil
					}
					return response(dictionarySample), nil
				}
				return response(`[{"translations":[{"text":"translated","to":"` + r.URL.Query().Get("to") + `"}]}]`), nil
			}))
			defer s.Close()
			b.ReportAllocs()
			for b.Loop() {
				if _, err := s.Translate(context.Background(), tc.mode, tc.text); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkSessionCache64(b *testing.B) {
	s := NewSession(nil)
	defer s.Close()
	for i := 0; i < 64; i++ {
		s.put(fmt.Sprint(i), Result{Kind: TranslationKind, Text: strings.Repeat("public sample ", 30)})
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, hit := s.get("0"); !hit {
			b.Fatal("cache miss")
		}
	}
}

func BenchmarkValidate3000(b *testing.B) {
	text := strings.Repeat("译", 3000)
	b.ReportAllocs()
	for b.Loop() {
		if err := Validate(text); err != nil {
			b.Fatal(err)
		}
	}
}
