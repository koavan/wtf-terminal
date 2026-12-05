package apiclient

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"time"
)

const (
	// Requests kept in the history, newest first.
	maxHistory = 50
	// A request whose body is bigger than this isn't kept.
	maxHistoryBody = 256 << 10
)

// Entry is a request sent from an API tab, as the history keeps it:
// credentials left out (ForDisk), with how it went.
type Entry struct {
	Request Request `json:"request"`
	// The response's status; 0 when it failed.
	Status int    `json:"status"`
	Error  string `json:"error"`
	Millis int64  `json:"millis"`
	// When it was sent, Unix milliseconds.
	At int64 `json:"at"`
}

// History is the requests sent from API tabs, newest first, shared by all
// windows. The same request sent again moves to the top.
func (s *Service) History() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadHistory()
	return append([]Entry{}, s.history...)
}

// ClearHistory forgets every request in the history.
func (s *Service) ClearHistory() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history = []Entry{}
	s.historyLoaded = true
	if s.historyFile == "" {
		return nil
	}
	if err := os.Remove(s.historyFile); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *Service) loadHistory() {
	if s.historyLoaded {
		return
	}
	s.historyLoaded = true
	s.history = []Entry{}
	if s.historyFile == "" {
		return
	}
	data, err := os.ReadFile(s.historyFile)
	if err != nil {
		return
	}
	var es []Entry
	if json.Unmarshal(data, &es) == nil {
		if len(es) > maxHistory {
			es = es[:maxHistory]
		}
		s.history = es
	}
}

// remember puts a sent request at the top of the history and saves it.
func (s *Service) remember(r Request, res Response, err error, at time.Time) {
	if len(r.Body) > maxHistoryBody {
		return
	}
	e := Entry{Request: ForDisk(r), Status: res.Status, Millis: res.Millis, At: at.UnixMilli()}
	if e.Request.Headers == nil {
		e.Request.Headers = []Header{}
	}
	if err != nil {
		e.Status, e.Error = 0, err.Error()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadHistory()
	list := []Entry{e}
	for _, old := range s.history {
		if !sameRequest(old.Request, e.Request) {
			list = append(list, old)
		}
	}
	if len(list) > maxHistory {
		list = list[:maxHistory]
	}
	s.history = list
	if s.historyFile == "" {
		return
	}
	data, mErr := json.Marshal(list)
	if mErr != nil {
		return
	}
	// Written whole then renamed, so a crash leaves the old file.
	tmp := s.historyFile + ".tmp"
	if os.MkdirAll(filepath.Dir(s.historyFile), 0o700) != nil || os.WriteFile(tmp, data, 0o600) != nil {
		return
	}
	_ = os.Rename(tmp, s.historyFile)
}

func sameRequest(a, b Request) bool {
	norm := func(r Request) Request {
		if len(r.Headers) == 0 {
			r.Headers = nil
		}
		if len(r.Vars) == 0 {
			r.Vars = nil
		}
		return r
	}
	return reflect.DeepEqual(norm(a), norm(b))
}
