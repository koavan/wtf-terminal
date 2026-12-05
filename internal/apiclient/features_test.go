package apiclient

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestExpand(t *testing.T) {
	r := Request{
		URL:     "https://{{host}}/users/{{ id }}?q={{%20id%20}}",
		Headers: []Header{{Name: "Authorization", Value: "Bearer {{TOKEN}}"}, {Name: "X-Off", Value: "{{nope}}", Off: true}},
		Body:    `{"id": "{{id}}"}`,
		Vars:    []Header{{Name: "host", Value: "x.io"}, {Name: "id", Value: "7"}, {Name: "TOKEN", Value: "s3cret"}, {Name: "unused", Value: "u"}},
	}
	got, err := Expand(r)
	if err != nil {
		t.Fatal(err)
	}
	if got.URL != "https://x.io/users/7?q=7" || got.Body != `{"id": "7"}` || got.Headers[0].Value != "Bearer s3cret" {
		t.Errorf("expanded %+v", got)
	}
	// An off header isn't sent, so its references don't matter.
	if got.Headers[1].Value != "{{nope}}" {
		t.Errorf("off header %+v", got.Headers[1])
	}
	if r.URL != "https://{{host}}/users/{{ id }}?q={{%20id%20}}" {
		t.Error("Expand changed its argument")
	}

	for _, c := range []struct {
		vars []Header
		want string
	}{
		{nil, "{{host}}, {{id}}, {{TOKEN}} aren't set"},
		{[]Header{{Name: "host", Value: "h"}, {Name: "id", Value: "1"}, {Name: "TOKEN", Value: "t", Off: true}}, "{{TOKEN}} isn't set"},
		{[]Header{{Name: "host", Value: "h"}, {Name: "id", Value: "1"}, {Name: "TOKEN"}}, "{{TOKEN}} is empty"},
	} {
		r.Vars = c.vars
		if _, err := Expand(r); err == nil || !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("vars %v: error %v, want %q…", c.vars, err, c.want)
		}
	}
}

func TestForDisk(t *testing.T) {
	r := Request{
		Headers: []Header{
			{Name: "Authorization", Value: "Bearer {{TOKEN}}"},
			{Name: "Cookie", Value: "a=1"},
			{Name: "X-Api-Key", Value: "{{KEY}}-suffix"},
			{Name: "Accept", Value: "*/*"},
		},
		Vars: []Header{{Name: "TOKEN", Value: "t"}, {Name: "host", Value: "x.io"}},
	}
	got := ForDisk(r)
	want := []string{"Bearer {{TOKEN}}", "", "", "*/*"}
	for i, h := range got.Headers {
		if h.Value != want[i] {
			t.Errorf("header %s = %q, want %q", h.Name, h.Value, want[i])
		}
	}
	if got.Vars[0].Value != "" || got.Vars[1].Value != "x.io" {
		t.Errorf("vars %+v", got.Vars)
	}
	if r.Vars[0].Value != "t" || r.Headers[1].Value != "a=1" {
		t.Error("ForDisk changed its argument")
	}
}

func TestParseCurlVariables(t *testing.T) {
	r, err := ParseCurl(`curl -H "Authorization: Bearer $TOKEN" -H 'X-Literal: $NOT' "https://${HOST}/a?b=$TOKEN" -d "{\"price\": \"\$5\"}"`)
	if err != nil {
		t.Fatal(err)
	}
	if r.URL != "https://{{HOST}}/a?b={{TOKEN}}" || r.Headers[0].Value != "Bearer {{TOKEN}}" || r.Headers[1].Value != "$NOT" || r.Body != `{"price": "$5"}` {
		t.Errorf("parsed %+v", r)
	}
	if want := []Header{{Name: "TOKEN"}, {Name: "HOST"}}; !reflect.DeepEqual(r.Vars, want) {
		t.Errorf("vars %+v", r.Vars)
	}
	if r, err := ParseCurl(`$ curl x.io/$`); err != nil || r.URL != "x.io/$" {
		t.Errorf("a lone $: %+v %v", r, err)
	}
	for _, c := range []string{`curl "${A:-b}"`, `curl "$(id)"`, "curl \"`id`\"", `curl -u "$U:$P" x.io`} {
		if _, err := ParseCurl(c); err == nil {
			t.Errorf("%s: no error", c)
		}
	}
}

func TestFilterJSON(t *testing.T) {
	doc := []byte(`{"z": 1, "items": [{"id": 1, "name": "a", "tags": ["x"]}, {"id": 2, "name": "b"}], "a b": {"c": true}}`)
	for _, c := range []struct{ path, want string }{
		{"", "{\n  \"z\": 1,\n  \"items\": ["},
		{".", "{\n  \"z\": 1,"},
		{".items[0].name", `"a"`},
		{"items[-1].id", "2"},
		{".items[].id", "[\n  1,\n  2\n]"},
		{".items[*].tags[0]", "[\n  \"x\",\n  null\n]"},
		{`.["a b"].c`, "true"},
		{".[]", "[\n  1,\n  ["},
	} {
		got, err := FilterJSON(doc, c.path)
		if err != nil {
			t.Errorf("%q: %v", c.path, err)
			continue
		}
		if !strings.HasPrefix(got, c.want) {
			t.Errorf("%q = %q, want %q…", c.path, got, c.want)
		}
	}
	for _, c := range []struct{ path, want string }{
		{".nope", `no key "nope" in the document`},
		{".items[5]", "no [5]: .items has 2 item(s)"},
		{".z.y", `no key "y": .z is a number, not an object`},
		{".items[x]", "[x] isn't an index"},
		{".items[0", "a [ isn't closed"},
	} {
		if _, err := FilterJSON(doc, c.path); err == nil || !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("%q: error %v, want %q…", c.path, err, c.want)
		}
	}
	if _, err := FilterJSON([]byte("<html>"), ".a"); err == nil {
		t.Error("filtered HTML")
	}
}

func TestSendKeepsBodyTimingAndHistory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Redirect(w, r, "/data.bin", http.StatusFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer t0k" {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write([]byte{1, 0, 2})
	}))
	defer srv.Close()

	dir := t.TempDir()
	s := NewService(dir)
	req := Request{
		Method:  "GET",
		URL:     srv.URL + "/old",
		Headers: []Header{{Name: "Authorization", Value: "Bearer {{TOKEN}}"}},
		Vars:    []Header{{Name: "TOKEN", Value: "t0k"}},
	}
	res, err := s.Send("tab", req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != 200 || !res.Binary || res.FileName != "data.bin" {
		t.Errorf("response %+v", res)
	}
	if res.Timing.Redirects != 1 || res.Timing.Total <= 0 || res.Timing.Remote == "" {
		t.Errorf("timing %+v", res.Timing)
	}
	if !strings.Contains(res.Details, "Redirects        1") || !strings.Contains(res.Details, "No TLS") {
		t.Errorf("details:\n%s", res.Details)
	}

	out := filepath.Join(dir, "saved.bin")
	if err := s.SaveBody("tab", out); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(out); string(b) != "\x01\x00\x02" {
		t.Errorf("saved %q", b)
	}
	if _, err := s.Filter("tab", ".a"); err == nil {
		t.Error("filtered a binary body")
	}
	s.Forget("tab")
	if err := s.SaveBody("tab", out); err == nil {
		t.Error("saved a forgotten body")
	}

	// A missing variable isn't sent, so it isn't history.
	if _, err := s.Send("tab", Request{URL: srv.URL + "/{{x}}"}); err == nil {
		t.Error("sent with a missing variable")
	}
	// The same request again moves to the top rather than repeating.
	s.Send("tab", Request{URL: srv.URL + "/other"})
	s.Send("tab", req)
	h := s.History()
	if len(h) != 2 || h[0].Request.URL != req.URL || h[1].Status != 401 {
		t.Fatalf("history %+v", h)
	}
	// On disk: the header (only a variable) kept, the variable's value not.
	data, _ := os.ReadFile(filepath.Join(dir, "api-history.json"))
	if strings.Contains(string(data), "t0k") || !strings.Contains(string(data), "Bearer {{TOKEN}}") {
		t.Errorf("history file: %s", data)
	}
	if got := NewService(dir).History(); len(got) != 2 {
		t.Errorf("reloaded %d entries", len(got))
	}
	if err := s.ClearHistory(); err != nil || len(s.History()) != 0 || len(NewService(dir).History()) != 0 {
		t.Errorf("clear: %v", err)
	}
}

func TestCurlExpands(t *testing.T) {
	s := NewService("")
	got, err := s.Curl(Request{URL: "https://{{h}}/", Vars: []Header{{Name: "h", Value: "x.io"}}}, false)
	if err != nil || got != "curl 'https://x.io/'" {
		t.Errorf("%q %v", got, err)
	}
	if _, err := s.Curl(Request{URL: "https://{{h}}/"}, false); err == nil {
		t.Error("no error for a missing variable")
	}
}

func TestFileName(t *testing.T) {
	for _, c := range []struct{ url, ct, want string }{
		{"https://x.io/", "application/json", "response.json"},
		{"https://x.io/a/report.csv?x=1", "text/csv", "report.csv"},
		{"https://x.io/users", "application/vnd.api+json", "users.json"},
		{"https://x.io/page", "text/html; charset=utf-8", "page.html"},
		{"https://x.io/blob", "", "blob"},
	} {
		req := httptest.NewRequest("GET", c.url, nil)
		if got := fileName(req.URL, c.ct); got != c.want {
			t.Errorf("%s %s = %q, want %q", c.url, c.ct, got, c.want)
		}
	}
}

func TestDetailsTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	s := NewService("")
	if _, err := s.Send("t", Request{URL: srv.URL}); err == nil {
		t.Fatal("a self-signed certificate passed")
	}
	res, err := s.Send("t", Request{URL: srv.URL, Insecure: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"TLS handshake", "Version          TLS 1.3", "Verified         no: certificate checks are off (-k)", "Certificate\n  Subject", "Expires"} {
		if !strings.Contains(res.Details, want) {
			t.Errorf("details lack %q:\n%s", want, res.Details)
		}
	}
}

func TestUnlisted(t *testing.T) {
	r := Request{URL: "{{a}}/{{host}}", Headers: []Header{{Name: "X", Value: "{{b}} {{a}}"}}, Body: "{{c}}", Vars: []Header{{Name: "host"}}}
	if got := Unlisted(r); !reflect.DeepEqual(got, []string{"a", "c", "b"}) {
		t.Errorf("got %v", got)
	}
}
