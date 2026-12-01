package translate

import (
	"context"
	"net/http"
	"testing"
)

func TestMicrosoftSelectsOnlyUnambiguousRequestedTarget(t *testing.T) {
	for _, tc := range []struct {
		name, target, translations, want string
	}{
		{"english", "en", `[{"text":"English result","to":"en"}]`, "English result"},
		{"chinese", "zh-Hans", `[{"text":"中文结果","to":"zh-Hans"}]`, "中文结果"},
		{"single-legacy-result", "en", `[{"text":"Legacy result"}]`, "Legacy result"},
		{"matching-result-is-second", "en", `[{"text":"错误目标","to":"zh-Hans"},{"text":"English result","to":"en"}]`, "English result"},
		{"unlabelled-first-result", "en", `[{"text":"Unlabelled result"},{"text":"English result","to":"en"}]`, "English result"},
		{"wrong-target", "en", `[{"text":"错误目标","to":"zh-Hans"}]`, ""},
		{"empty-returned-target", "en", `[{"text":"Result","to":""}]`, ""},
		{"null-returned-target", "en", `[{"text":"Result","to":null}]`, ""},
		{"numeric-returned-target", "en", `[{"text":"Result","to":1}]`, ""},
		{"different-script", "zh-Hans", `[{"text":"結果","to":"zh-Hant"}]`, ""},
		{"ambiguous-legacy-results", "en", `[{"text":"First"},{"text":"Second"}]`, ""},
		{"duplicate-target", "en", `[{"text":"First","to":"en"},{"text":"Second","to":"en"}]`, ""},
		{"empty-matching-result", "en", `[{"text":"Wrong target","to":"zh-Hans"},{"text":" ","to":"en"}]`, ""},
		{"no-matching-target", "en", `[{"text":"中文","to":"zh-Hans"},{"text":"Français","to":"fr"}]`, ""},
		{"empty-requested-target", "", `[{"text":"Result"}]`, ""},
		{"unsupported-requested-target", "fr", `[{"text":"Français","to":"fr"}]`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := microsoft.result(context.Background(), []byte(`[{"translations":`+tc.translations+`}]`), tc.target)
			if tc.want == "" {
				if err != ErrResponse || result.Text != "" {
					t.Fatal("unverified target was accepted", result, err)
				}
				return
			}
			if err != nil || result.Text != tc.want {
				t.Fatal("requested translation was not selected", result, err)
			}
		})
	}
}

func TestServiceDeliversOnlyRequestedTarget(t *testing.T) {
	for _, tc := range []struct {
		name, text, target string
		mode               Mode
	}{
		{"input-chinese", "你好，世界", "en", Input},
		{"input-english", "Hello, world!", "zh-Hans", Input},
		{"selected-sentence", "Hello, world!", "zh-Hans", Selection},
		{"dictionary-fallback", "missingword", "zh-Hans", Selection},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, matching := range []bool{false, true} {
				service := NewServiceWithTransport(roundTrip(func(request *http.Request) (*http.Response, error) {
					if request.URL.Host == "dict.youdao.com" {
						return response(`{}`), nil
					}
					if request.URL.Query().Get("to") != tc.target {
						t.Fatal("unexpected request target", request.URL.Query().Get("to"))
					}
					translations := `[{"text":"Incorrect result","to":"fr"}`
					if matching {
						translations += `,{"text":"Verified result","to":"` + tc.target + `"}`
					}
					translations += `]`
					return response(`[{"detectedLanguage":{"language":"en","score":1},"translations":` + translations + `}]`), nil
				}))
				result, err := service.Translate(context.Background(), tc.mode, tc.text)
				service.Close()
				if !matching {
					if err != ErrResponse || result.CopyText() != "" {
						t.Fatal("wrong-target text was shown", result, err)
					}
					continue
				}
				if err != nil || result.Text != "Verified result" || result.CopyText() != result.Text {
					t.Fatal("verified target did not reach the expected input/selection result", result, err)
				}
			}
		})
	}
}
