package translate

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Service struct {
	client *http.Client
}

func NewService() *Service { return NewServiceWithTransport(nil) }

func NewServiceWithTransport(transport http.RoundTripper) *Service {
	if transport == nil {
		transport = &http.Transport{Proxy: http.ProxyFromEnvironment, DialContext: (&net.Dialer{Timeout: 2 * time.Second, KeepAlive: 30 * time.Second}).DialContext, TLSHandshakeTimeout: 2 * time.Second, ResponseHeaderTimeout: 7 * time.Second, IdleConnTimeout: 30 * time.Second, MaxIdleConns: 4, MaxConnsPerHost: 2, ForceAttemptHTTP2: true}
	}
	return &Service{client: &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (s *Service) Close() { s.client.CloseIdleConnections() }

var wordPattern = regexp.MustCompile(`^[A-Za-z]+(?:['’\-][A-Za-z]+)*$`)

func HasHan(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) })
}

func TargetLanguage(text string) string {
	if HasHan(text) {
		return "en"
	}
	return "zh-Hans"
}

func IsWord(text string) bool {
	return wordPattern.MatchString(text)
}
func Validate(text string) error {
	if strings.TrimSpace(text) == "" {
		return ErrEmpty
	}
	if !utf8.ValidString(text) {
		return ErrInvalidText
	}
	if len(text) > 16<<10 || utf8.RuneCountInString(text) > 3000 {
		return ErrTooLong
	}
	return nil
}
func (s *Service) Translate(ctx context.Context, mode Mode, text string) (Result, error) {
	if err := Validate(text); err != nil {
		return Result{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	query := strings.TrimSpace(text)
	input := requestInput{Text: query, To: TargetLanguage(query)}
	if mode == Selection {
		if input.To == "en" && strings.ContainsFunc(query, func(r rune) bool { return unicode.Is(unicode.Latin, r) }) {

			input.From = "zh-Hans"
		} else if input.To == "zh-Hans" {
			input.From = "en"
		}
		if input.From == "en" && IsWord(query) {
			result, err := s.run(ctx, youdao, input, 3*time.Second)
			if ctx.Err() != nil {
				return Result{}, publicError(ctx.Err())
			}
			if err == nil && result.Kind == DictionaryKind && result.Dictionary != nil && len(result.Dictionary.Groups) > 0 {
				return result, nil
			}
		}
	}
	result, err := s.run(ctx, microsoft, input, 7*time.Second)
	if err != nil {
		return Result{}, publicError(err)
	}
	return result, nil
}
func (s *Service) run(ctx context.Context, p provider, input requestInput, timeout time.Duration) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	spec, err := p.request(ctx, input)
	if err != nil {
		return Result{}, err
	}
	data, err := s.fetch(ctx, spec, maxResponseBytes)
	if err != nil {
		return Result{}, err
	}
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	return p.result(ctx, data, input.To)
}
func validURL(raw string, audio bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" {
		return false
	}
	if audio {
		return u.Host == "dict.youdao.com" && u.Path == "/dictvoice"
	}
	return u.Host == "dict.youdao.com" && u.Path == "/jsonapi" || u.Host == "edge.microsoft.com" && u.Path == "/translate/translatetext"
}
func (s *Service) fetch(ctx context.Context, spec requestSpec, limit int64) ([]byte, error) {
	if !validURL(spec.URL, false) && !validURL(spec.URL, true) {
		return nil, ErrResponse
	}
	if spec.Method != "GET" && spec.Method != "POST" {
		return nil, ErrResponse
	}
	req, err := http.NewRequestWithContext(ctx, spec.Method, spec.URL, strings.NewReader(spec.Body))
	if err != nil {
		return nil, ErrResponse
	}
	req.Header.Set("User-Agent", "selgo/0.1.0")
	for key, value := range spec.Headers {
		if strings.EqualFold(key, "Content-Type") {
			req.Header.Set(key, value)
		}
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, publicError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, ErrUnavailable
	}
	if resp.ContentLength > limit {
		return nil, ErrResponse
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, publicError(err)
	}
	if int64(len(data)) > limit {
		return nil, ErrResponse
	}
	return data, nil
}
func (s *Service) Audio(ctx context.Context, rawURL string) ([]byte, error) {
	if !validURL(rawURL, true) {
		return nil, ErrAudio
	}
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	data, err := s.fetch(ctx, requestSpec{Method: "GET", URL: rawURL}, 1<<20)
	if err != nil {
		return nil, ErrAudio
	}
	return data, nil
}

func publicError(err error) error {
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrTimeout
	}
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		return ErrTimeout
	}
	if errors.Is(err, ErrResponse) || errors.Is(err, ErrUnavailable) || errors.Is(err, ErrTimeout) {
		return err
	}
	return ErrNetwork
}
