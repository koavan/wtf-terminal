package apiclient

import (
	"fmt"
	"regexp"
	"strings"
)

// A variable reference: {{name}}, spaces allowed inside the braces (as
// %20 too, once a query parameter's been edited).
var varRef = regexp.MustCompile(`\{\{(?:\s|%20)*([A-Za-z_][A-Za-z0-9_.-]*)(?:\s|%20)*\}\}`)

// IsSecret: header and variable names whose values are credentials by
// definition or by name, shown masked and never written to disk.
func IsSecret(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	switch n {
	case "authorization", "proxy-authorization", "cookie", "set-cookie":
		return true
	}
	for _, w := range []string{"token", "secret", "password", "api-key", "apikey", "api_key", "session"} {
		if strings.Contains(n, w) {
			return true
		}
	}
	return false
}

// OnlyVariables says a credential header's value holds nothing secret
// itself: just variables, perhaps after an auth scheme ("Bearer {{TOKEN}}").
// Such a value is kept on disk; the variables' values are not.
func OnlyVariables(value string) bool {
	if !varRef.MatchString(value) {
		return false
	}
	rest := strings.ToLower(strings.TrimSpace(varRef.ReplaceAllString(value, "")))
	switch rest {
	case "", "bearer", "basic", "token", "bot":
		return true
	}
	return false
}

// ForDisk is the request as written to the saved session or the history:
// credential header and variable values left out, unless a header's value
// is only variables.
func ForDisk(r Request) Request {
	hs := make([]Header, len(r.Headers))
	for i, h := range r.Headers {
		if IsSecret(h.Name) && !OnlyVariables(h.Value) {
			h.Value = ""
		}
		hs[i] = h
	}
	r.Headers = hs
	if r.Vars != nil {
		vs := make([]Header, len(r.Vars))
		for i, v := range r.Vars {
			if IsSecret(v.Name) {
				v.Value = ""
			}
			vs[i] = v
		}
		r.Vars = vs
	}
	return r
}

// Expand fills the request's {{variables}} in from its Vars: in the URL,
// header names and values, and the body. A reference to a variable that
// isn't there, is ticked off or is empty is an error, so nothing is sent
// with a hole in it.
func Expand(r Request) (Request, error) {
	vals := map[string]string{}
	for _, v := range r.Vars {
		if n := strings.TrimSpace(v.Name); n != "" && !v.Off {
			vals[n] = v.Value
		}
	}
	var missing, empty []string
	seen := map[string]bool{}
	sub := func(s string) string {
		return varRef.ReplaceAllStringFunc(s, func(m string) string {
			name := varRef.FindStringSubmatch(m)[1]
			v, ok := vals[name]
			if !seen[name] {
				seen[name] = true
				if !ok {
					missing = append(missing, name)
				} else if v == "" {
					empty = append(empty, name)
				}
			}
			return v
		})
	}
	out := r
	out.URL = sub(r.URL)
	out.Headers = make([]Header, len(r.Headers))
	for i, h := range r.Headers {
		if h.Off {
			out.Headers[i] = h
			continue
		}
		out.Headers[i] = Header{Name: sub(h.Name), Value: sub(h.Value)}
	}
	out.Body = sub(r.Body)
	switch {
	case len(missing) > 0:
		return r, fmt.Errorf("%s %s set: add %s under Variables", refs(missing), plural(missing, "isn't", "aren't"), plural(missing, "it", "them"))
	case len(empty) > 0:
		return r, fmt.Errorf("%s %s empty: fill %s in under Variables", refs(empty), plural(empty, "is", "are"), plural(empty, "it", "them"))
	}
	return out, nil
}

func refs(names []string) string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = "{{" + n + "}}"
	}
	return strings.Join(out, ", ")
}

func plural(names []string, one, many string) string {
	if len(names) == 1 {
		return one
	}
	return many
}

// Unlisted is the names a request refers to ({{name}}) that have no
// variable yet, in order: the URL, the body, then the headers.
func Unlisted(r Request) []string {
	have := map[string]bool{}
	for _, v := range r.Vars {
		have[strings.TrimSpace(v.Name)] = true
	}
	texts := []string{r.URL, r.Body}
	for _, h := range r.Headers {
		texts = append(texts, h.Name, h.Value)
	}
	var out []string
	for _, t := range texts {
		for _, m := range varRef.FindAllStringSubmatch(t, -1) {
			if n := m[1]; !have[n] {
				have[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}
