package translate

import (
	"context"
	"net/url"
	"regexp"
	"strings"
)

var sensePattern = regexp.MustCompile(`(?i)^((?:[a-z]+\.?\s*[/＆&]\s*)*[a-z]+\.)\s*(.+)$`)

func parseYoudao(ctx context.Context, payload any) (Result, error) {
	dictionary := &Dictionary{}
	groups := make(map[string]int)
	for _, word := range jsonArray(jsonField(payload, "ec", "word")) {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		if dictionary.Headword == "" {
			var headword strings.Builder
			if err := youdaoTexts(ctx, jsonField(word, "return-phrase"), func(text string) { headword.WriteString(text) }); err != nil {
				return Result{}, err
			}
			dictionary.Headword = strings.TrimSpace(headword.String())
		}
		if dictionary.UK == "" {
			dictionary.UK = jsonString(jsonField(word, "ukphone"))
		}
		if dictionary.US == "" {
			dictionary.US = jsonString(jsonField(word, "usphone"))
		}
		if dictionary.UKAudio == "" {
			dictionary.UKAudio = youdaoAudio(jsonString(jsonField(word, "ukspeech")))
		}
		if dictionary.USAudio == "" {
			dictionary.USAudio = youdaoAudio(jsonString(jsonField(word, "usspeech")))
		}
		for _, item := range jsonArray(jsonField(word, "trs")) {
			for _, tr := range jsonArray(jsonField(item, "tr")) {
				err := youdaoTexts(ctx, jsonField(tr, "l"), func(raw string) {
					line := strings.TrimSpace(raw)
					if line == "" {
						return
					}
					pos, meaning := "释义", line
					if match := sensePattern.FindStringSubmatch(line); match != nil {
						pos, meaning = match[1], match[2]
					}
					index, ok := groups[pos]
					if !ok {
						index = len(dictionary.Groups)
						groups[pos] = index
						dictionary.Groups = append(dictionary.Groups, SenseGroup{POS: pos})
					}
					dictionary.Groups[index].Meanings = append(dictionary.Groups[index].Meanings, meaning)
				})
				if err != nil {
					return Result{}, err
				}
			}
		}
		for _, entry := range jsonArray(jsonField(word, "wfs")) {
			if value, ok := jsonField(entry, "wf", "value").(string); ok {
				name := jsonString(jsonField(entry, "wf", "name"))
				if name == "" {
					name = "词形"
				}
				dictionary.Forms = append(dictionary.Forms, WordForm{Name: name, Word: value})
			}
		}
	}
	for _, tag := range jsonArray(jsonField(payload, "ec", "exam_type")) {
		if text, ok := tag.(string); ok {
			dictionary.Tags = append(dictionary.Tags, text)
		}
	}
	seenSynonyms := make(map[string]bool)
	for _, group := range jsonArray(jsonField(payload, "syno", "synos")) {
		meaning := jsonString(jsonField(group, "syno", "tran"))
		for _, item := range jsonArray(jsonField(group, "syno", "ws")) {
			word := strings.TrimSpace(jsonString(item))
			if word == "" {
				word = strings.TrimSpace(jsonString(jsonField(item, "w")))
			}
			if word != "" && !seenSynonyms[word] {
				dictionary.Synonyms = append(dictionary.Synonyms, RelatedWord{Word: word, Meaning: meaning})
				seenSynonyms[word] = true
			}
		}
	}
	for _, relation := range jsonArray(jsonField(payload, "rel_word", "rels")) {
		for _, item := range jsonArray(jsonField(relation, "rel", "words")) {
			if word, ok := jsonField(item, "word").(string); ok {
				dictionary.Related = append(dictionary.Related, RelatedWord{Word: word, Meaning: jsonString(jsonField(item, "tran"))})
			}
		}
	}
	if dictionary.Headword == "" || len(dictionary.Groups) == 0 {
		return Result{Kind: NotFoundKind, Source: "有道词典"}, nil
	}
	return Result{Kind: DictionaryKind, Source: "有道词典", Dictionary: dictionary}, nil
}

func youdaoTexts(ctx context.Context, value any, visit func(string)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch value := value.(type) {
	case string:
		visit(value)
	case []any:
		for _, item := range value {
			if err := youdaoTexts(ctx, item, visit); err != nil {
				return err
			}
		}
	case map[string]any:
		if child, ok := value["l"]; ok {
			return youdaoTexts(ctx, child, visit)
		}
		if child, ok := value["i"]; ok {
			return youdaoTexts(ctx, child, visit)
		}
	}
	return nil
}

func youdaoAudio(parameter string) string {
	if parameter == "" {
		return ""
	}
	parts := strings.Split(parameter, "&")
	kind := "2"
	for _, part := range parts {
		if part == "type=1" {
			kind = "1"
			break
		}
	}
	return "https://dict.youdao.com/dictvoice?audio=" + url.QueryEscape(parts[0]) + "&type=" + kind
}
