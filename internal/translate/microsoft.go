package translate

import "strings"

func parseMicrosoft(payload any, target string) (Result, error) {
	if target != "en" && target != "zh-Hans" {
		return Result{}, ErrResponse
	}
	items := jsonArray(payload)
	if len(items) != 1 {
		return Result{}, ErrResponse
	}
	translations := jsonArray(jsonField(items[0], "translations"))
	if len(translations) == 0 {
		return Result{}, ErrResponse
	}
	var selected any
	matches := 0
	for _, translation := range translations {
		object, ok := translation.(map[string]any)
		if !ok {
			continue
		}
		if rawTarget, present := object["to"]; present {
			language, valid := rawTarget.(string)
			if !valid || language != target {
				continue
			}
		} else if len(translations) != 1 {

			continue
		}
		selected = translation
		matches++
	}
	if matches != 1 {
		return Result{}, ErrResponse
	}
	text := jsonString(jsonField(selected, "text"))
	if strings.TrimSpace(text) == "" {
		return Result{}, ErrResponse
	}
	result := Result{Kind: TranslationKind, Source: "微软翻译（Edge 接口）", Text: text}
	detection := jsonField(items[0], "detectedLanguage")
	if language, ok := jsonField(detection, "language").(string); ok {
		result.Detected = &Detection{Language: language}
		if score, ok := jsonField(detection, "score").(float64); ok && score >= 0 && score <= 1 {
			result.Detected.Score = &score
		}
	}
	return result, nil
}
