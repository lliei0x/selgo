package translate

import (
	"errors"
	"strings"
)

type Mode string

const (
	Selection Mode = "selection"
	Input     Mode = "input"
)

type Kind string

const (
	DictionaryKind  Kind = "dictionary"
	TranslationKind Kind = "translation"
	NotFoundKind    Kind = "not_found"
)

var (
	ErrEmpty       = errors.New("请输入或选择要翻译的文字")
	ErrTooLong     = errors.New("文字太长，最多 3,000 个字符")
	ErrInvalidText = errors.New("文字格式无法识别，请重新输入或粘贴")
	ErrNetwork     = errors.New("无法连接翻译服务，请检查网络后重试")
	ErrTimeout     = errors.New("翻译超时，请重试")
	ErrResponse    = errors.New("暂时无法读取翻译结果，请稍后重试")
	ErrUnavailable = errors.New("翻译服务暂时不可用，请稍后重试")
	ErrAudio       = errors.New("发音暂时不可用")
)

type SenseGroup struct {
	POS      string   `json:"pos"`
	Meanings []string `json:"meanings"`
}
type WordForm struct {
	Name string `json:"name"`
	Word string `json:"word"`
}
type RelatedWord struct {
	Word    string `json:"word"`
	Meaning string `json:"meaning"`
}
type Dictionary struct {
	Headword string        `json:"headword"`
	UK       string        `json:"uk"`
	US       string        `json:"us"`
	UKAudio  string        `json:"ukAudio"`
	USAudio  string        `json:"usAudio"`
	Tags     []string      `json:"tags"`
	Groups   []SenseGroup  `json:"groups"`
	Forms    []WordForm    `json:"forms"`
	Synonyms []RelatedWord `json:"synonyms,omitempty"`
	Related  []RelatedWord `json:"related"`
}
type Detection struct {
	Language string   `json:"language"`
	Score    *float64 `json:"score,omitempty"`
}
type Result struct {
	Kind       Kind        `json:"kind"`
	Source     string      `json:"source"`
	Text       string      `json:"text,omitempty"`
	Dictionary *Dictionary `json:"dictionary,omitempty"`
	Detected   *Detection  `json:"detected,omitempty"`
}

func (r Result) CopyText() string {
	if r.Dictionary == nil {
		return r.Text
	}
	var b strings.Builder
	b.WriteString(r.Dictionary.Headword)
	for _, g := range r.Dictionary.Groups {
		for _, m := range g.Meanings {
			b.WriteByte('\n')
			if g.POS != "" {
				b.WriteString(DisplayPOS(g.POS))
				b.WriteByte(' ')
			}
			b.WriteString(m)
		}
	}
	return b.String()
}

func DisplayPOS(pos string) string {
	parts := strings.FieldsFunc(pos, func(r rune) bool {
		return r == '/' || r == '&' || r == '＆' || r == '、' || r == ',' || r == '，'
	})
	labels := make([]string, 0, len(parts))
	for _, part := range parts {
		var label string
		switch strings.TrimSuffix(strings.ToLower(strings.TrimSpace(part)), ".") {
		case "n":
			label = "名词"
		case "v":
			label = "动词"
		case "vt":
			label = "及物动词"
		case "vi":
			label = "不及物动词"
		case "adj", "a":
			label = "形容词"
		case "adv", "ad":
			label = "副词"
		case "prep":
			label = "介词"
		case "pron":
			label = "代词"
		case "num":
			label = "数词"
		case "conj":
			label = "连词"
		case "int", "interj":
			label = "感叹词"
		case "art":
			label = "冠词"
		case "det":
			label = "限定词"
		case "aux":
			label = "助动词"
		case "modal":
			label = "情态动词"
		case "abbr":
			label = "缩写"
		case "prefix":
			label = "前缀"
		case "suffix":
			label = "后缀"
		case "phrase":
			label = "短语"
		default:
			return pos
		}
		labels = append(labels, label)
	}
	return strings.Join(labels, "、")
}
