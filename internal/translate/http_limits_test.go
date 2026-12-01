package translate

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type trackedResponseBody struct {
	io.Reader
	closed    bool
	readBytes int
}

func (b *trackedResponseBody) Read(data []byte) (int, error) {
	n, err := b.Reader.Read(data)
	b.readBytes += n
	return n, err
}
func (b *trackedResponseBody) Close() error { b.closed = true; return nil }

type failingResponseReader struct{ err error }

func (r failingResponseReader) Read([]byte) (int, error) { return 0, r.err }

func TestFetchResponseBoundsAndFailureCloseBody(t *testing.T) {
	for _, test := range []struct {
		name   string
		status int
		length int64
		reader io.Reader
		want   error
		read   bool
	}{
		{"non200", 503, -1, strings.NewReader("ignored"), ErrUnavailable, false},
		{"declaredTooLarge", 200, 9, strings.NewReader("ignored"), ErrResponse, false},
		{"actualTooLarge", 200, -1, strings.NewReader(strings.Repeat("x", 1024)), ErrResponse, true},
		{"declaredBoundary", 200, 8, strings.NewReader("12345678"), nil, true},
		{"unknownBoundary", 200, -1, strings.NewReader("12345678"), nil, true},
		{"readFailure", 200, -1, failingResponseReader{errors.New("read failed")}, ErrNetwork, true},
		{"cancelledRead", 200, -1, failingResponseReader{context.Canceled}, context.Canceled, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := &trackedResponseBody{Reader: test.reader}
			s := NewServiceWithTransport(roundTrip(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: test.status, ContentLength: test.length, Body: body, Header: http.Header{}}, nil
			}))
			defer s.Close()
			data, err := s.fetch(context.Background(), requestSpec{Method: "GET", URL: "https://dict.youdao.com/jsonapi"}, 8)
			if !errors.Is(err, test.want) || !body.closed || body.readBytes > 9 {
				t.Fatal("response limit, error or cleanup contract changed", err, body.closed, body.readBytes)
			}
			if !test.read && body.readBytes != 0 {
				t.Fatal("rejected response body was read")
			}
			if test.want == nil && string(data) != "12345678" {
				t.Fatal("boundary response rejected")
			}
			if test.want != nil && len(data) != 0 {
				t.Fatal("failed response exposed partial content")
			}
		})
	}
}

func TestFetchDoesNotFollowRedirect(t *testing.T) {
	calls := 0
	body := &trackedResponseBody{Reader: strings.NewReader("redirect")}
	s := NewServiceWithTransport(roundTrip(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 302, Body: body, Header: http.Header{"Location": {"https://example.invalid/redirect"}}}, nil
	}))
	defer s.Close()
	_, err := s.fetch(context.Background(), requestSpec{Method: "GET", URL: "https://dict.youdao.com/jsonapi"}, 8)
	if err != ErrUnavailable || calls != 1 || !body.closed {
		t.Fatal("redirect was followed or body retained", err, calls)
	}
}

func TestAudioResponseBoundaryAndCancellation(t *testing.T) {
	for _, size := range []int{1 << 20, (1 << 20) + 1} {
		body := &trackedResponseBody{Reader: strings.NewReader(strings.Repeat("x", size))}
		s := NewServiceWithTransport(roundTrip(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, ContentLength: -1, Body: body, Header: http.Header{}}, nil
		}))
		data, err := s.Audio(context.Background(), "https://dict.youdao.com/dictvoice?audio=word&type=1")
		s.Close()
		if !body.closed || size == 1<<20 && (err != nil || len(data) != size) || size > 1<<20 && (err != ErrAudio || len(data) != 0) {
			t.Fatal("audio response boundary or cleanup changed", size, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := NewServiceWithTransport(roundTrip(func(request *http.Request) (*http.Response, error) {
		cancel()
		<-request.Context().Done()
		return nil, request.Context().Err()
	}))
	defer s.Close()
	if data, err := s.Audio(ctx, "https://dict.youdao.com/dictvoice?audio=word&type=1"); err != ErrAudio || len(data) != 0 {
		t.Fatal("cancelled audio returned content", err)
	}
}
