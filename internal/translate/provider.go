package translate

import (
	"context"
	"encoding/json"
	"net/url"
	"time"
)

type provider string

const (
	youdao           provider = "youdao"
	microsoft        provider = "microsoft"
	maxResponseBytes          = 2 << 20
)

type requestInput struct {
	Text string
	From string
	To   string
}
type requestSpec struct {
	Method  string
	URL     string
	Headers map[string]string
	Body    string
}

func (p provider) request(ctx context.Context, input requestInput) (requestSpec, error) {
	if err := ctx.Err(); err != nil {
		return requestSpec{}, err
	}
	switch p {
	case youdao:
		return requestSpec{Method: "GET", URL: "https://dict.youdao.com/jsonapi?q=" + url.QueryEscape(input.Text)}, nil
	case microsoft:
		query := url.Values{"to": {input.To}, "isEnterpriseClient": {"false"}}
		if input.From != "" {
			query.Set("from", input.From)
		}
		body, err := json.Marshal([]string{input.Text})
		if err != nil {
			return requestSpec{}, ErrResponse
		}
		return requestSpec{Method: "POST", URL: "https://edge.microsoft.com/translate/translatetext?" + query.Encode(), Headers: map[string]string{"Content-Type": "application/json"}, Body: string(body)}, nil
	default:
		return requestSpec{}, ErrResponse
	}
}

func (p provider) result(ctx context.Context, data []byte, target string) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if len(data) > maxResponseBytes {
		return Result{}, ErrResponse
	}

	var payload any
	err := json.Unmarshal(data, &payload)
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	if err != nil {
		return Result{}, ErrResponse
	}
	var result Result
	switch p {
	case youdao:
		result, err = parseYoudao(ctx, payload)
	case microsoft:
		result, err = parseMicrosoft(payload, target)
	default:
		err = ErrResponse
	}
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	return result, err
}

func jsonField(value any, path ...string) any {
	for _, key := range path {
		object, _ := value.(map[string]any)
		value = object[key]
	}
	return value
}
func jsonArray(value any) []any   { items, _ := value.([]any); return items }
func jsonString(value any) string { text, _ := value.(string); return text }
