package translate

import (
	"context"
	"encoding/json"
	"sync"
	"time"
)

type Translator interface {
	Translate(context.Context, Mode, string) (Result, error)
}
type cacheEntry struct {
	key     string
	data    []byte
	expires time.Time
}

type Session struct {
	mu         sync.Mutex
	translator Translator
	seq        uint64
	closed     bool
	cancel     context.CancelFunc
	cache      []cacheEntry
	bytes      int
}

func NewSession(t Translator) *Session { return &Session{translator: t} }
func (s *Session) Valid(id uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.closed && s.seq == id
}
func (s *Session) Invalidate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}
func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.seq++
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.cache = nil
	s.bytes = 0
}
func (s *Session) Request(mode Mode, text string, delay time.Duration, deliver func(uint64, Result, error)) uint64 {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return 0
	}
	s.seq++
	id := s.seq
	if s.cancel != nil {
		s.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.mu.Unlock()
	go func() {
		defer cancel()
		if delay > 0 {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-timer.C:
			case <-ctx.Done():
				return
			}
		}
		if !s.Valid(id) {
			return
		}
		key := string(mode) + "\x00" + text
		result, hit := s.get(key)
		var err error
		if !hit {
			result, err = s.translator.Translate(ctx, mode, text)
		}
		s.mu.Lock()
		valid := !s.closed && s.seq == id && ctx.Err() == nil
		if valid && err == nil && !hit {
			s.put(key, result)
		}
		s.mu.Unlock()
		if valid {
			deliver(id, result, err)
		}
	}()
	return id
}
func (s *Session) get(key string) (Result, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for i, e := range s.cache {
		if e.key == key && now.Before(e.expires) {
			var r Result
			if json.Unmarshal(e.data, &r) == nil {
				copy(s.cache[i:], s.cache[i+1:])
				s.cache[len(s.cache)-1] = e
				return r, true
			}
		}
	}
	return Result{}, false
}
func (s *Session) put(key string, result Result) {
	data, err := json.Marshal(result)
	if err != nil {
		return
	}
	size := len(key) + len(data)
	if size > 4<<20 {
		return
	}
	now := time.Now()
	kept := s.cache[:0]
	s.bytes = 0
	for _, e := range s.cache {
		if now.Before(e.expires) && e.key != key {
			kept = append(kept, e)
			s.bytes += len(e.key) + len(e.data)
		}
	}
	clear(s.cache[len(kept):])
	s.cache = kept
	for len(s.cache) > 0 && (len(s.cache) >= 64 || s.bytes+size > 4<<20) {
		s.bytes -= len(s.cache[0].key) + len(s.cache[0].data)
		s.cache[0] = cacheEntry{}
		s.cache = s.cache[1:]
	}
	s.cache = append(s.cache, cacheEntry{key, data, now.Add(5 * time.Minute)})
	s.bytes += size
}
