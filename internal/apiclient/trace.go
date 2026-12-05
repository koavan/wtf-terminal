package apiclient

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync"
	"time"
)

// Timing is where a request's time went, in milliseconds. With redirects
// the phases are the last request's; Total covers them all. A reused
// connection has no DNS, connect or TLS time.
type Timing struct {
	DNS       float64 `json:"dns"`
	Connect   float64 `json:"connect"`
	TLS       float64 `json:"tls"`
	Wait      float64 `json:"wait"`
	Download  float64 `json:"download"`
	Total     float64 `json:"total"`
	Reused    bool    `json:"reused"`
	Redirects int     `json:"redirects"`
	Remote    string  `json:"remote"`
}

// tracer notes when each phase of the request started and ended.
type tracer struct {
	mu                  sync.Mutex
	requests            int
	dnsStart, dnsDone   time.Time
	connStart, connDone time.Time
	tlsStart, tlsDone   time.Time
	wrote, firstByte    time.Time
	reused              bool
	remote              string
}

func (t *tracer) context(ctx context.Context) context.Context {
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GetConn: func(string) {
			t.mu.Lock()
			defer t.mu.Unlock()
			// A new request (a redirect): its phases replace the last one's.
			t.requests++
			t.dnsStart, t.dnsDone, t.connStart, t.connDone = time.Time{}, time.Time{}, time.Time{}, time.Time{}
			t.tlsStart, t.tlsDone, t.wrote, t.firstByte = time.Time{}, time.Time{}, time.Time{}, time.Time{}
		},
		DNSStart: func(httptrace.DNSStartInfo) { t.set(&t.dnsStart) },
		DNSDone:  func(httptrace.DNSDoneInfo) { t.set(&t.dnsDone) },
		ConnectStart: func(string, string) {
			t.mu.Lock()
			defer t.mu.Unlock()
			// Happy Eyeballs dials more than one: the first start counts.
			if t.connStart.IsZero() {
				t.connStart = time.Now()
			}
		},
		ConnectDone:       func(string, string, error) { t.set(&t.connDone) },
		TLSHandshakeStart: func() { t.set(&t.tlsStart) },
		TLSHandshakeDone:  func(tls.ConnectionState, error) { t.set(&t.tlsDone) },
		GotConn: func(i httptrace.GotConnInfo) {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.reused = i.Reused
			if i.Conn != nil {
				t.remote = i.Conn.RemoteAddr().String()
			}
		},
		WroteRequest:         func(httptrace.WroteRequestInfo) { t.set(&t.wrote) },
		GotFirstResponseByte: func() { t.set(&t.firstByte) },
	})
}

func (t *tracer) set(at *time.Time) {
	t.mu.Lock()
	*at = time.Now()
	t.mu.Unlock()
}

func ms(from, to time.Time) float64 {
	if from.IsZero() || to.IsZero() || to.Before(from) {
		return 0
	}
	return float64(to.Sub(from).Microseconds()) / 1000
}

func (t *tracer) timing(start, end time.Time) Timing {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := Timing{
		DNS:      ms(t.dnsStart, t.dnsDone),
		Connect:  ms(t.connStart, t.connDone),
		TLS:      ms(t.tlsStart, t.tlsDone),
		Wait:     ms(t.wrote, t.firstByte),
		Download: ms(t.firstByte, end),
		Total:    ms(start, end),
		Reused:   t.reused,
		Remote:   t.remote,
	}
	if t.requests > 1 {
		out.Redirects = t.requests - 1
	}
	return out
}

// describe is the Details view: timing, the connection, and its TLS.
func describe(r Response, res *http.Response, insecure bool) string {
	var b strings.Builder
	row := func(name, value string) { fmt.Fprintf(&b, "  %-16s %s\n", name, value) }
	t := r.Timing
	b.WriteString("Timing\n")
	if t.Reused {
		row("Connection", "reused (no DNS, connect or TLS)")
	} else {
		row("DNS lookup", msText(t.DNS))
		row("TCP connect", msText(t.Connect))
		if res.TLS != nil {
			row("TLS handshake", msText(t.TLS))
		}
	}
	row("Waiting (TTFB)", msText(t.Wait))
	row("Download", msText(t.Download))
	row("Total", msText(t.Total))
	if t.Redirects > 0 {
		row("", fmt.Sprintf("(the phases above are the last of %d requests)", t.Redirects+1))
	}

	b.WriteString("\nConnection\n")
	if t.Remote != "" {
		row("Remote address", t.Remote)
	}
	row("Protocol", r.Proto)
	if t.Redirects > 0 {
		row("Redirects", fmt.Sprintf("%d, ending at %s", t.Redirects, r.URL))
	}

	if res.TLS == nil {
		b.WriteString("\nNo TLS: the request went over plain HTTP.\n")
		return b.String()
	}
	cs := res.TLS
	b.WriteString("\nTLS\n")
	row("Version", tls.VersionName(cs.Version))
	row("Cipher", tls.CipherSuiteName(cs.CipherSuite))
	if cs.NegotiatedProtocol != "" {
		row("ALPN", cs.NegotiatedProtocol)
	}
	if insecure {
		row("Verified", "no: certificate checks are off (-k)")
	} else {
		row("Verified", "yes")
	}
	for i, c := range cs.PeerCertificates {
		if i == 0 {
			b.WriteString("\nCertificate\n")
		} else if i == 1 {
			b.WriteString("\nChain\n")
		}
		if i > 0 {
			row(fmt.Sprintf("%d", i), c.Subject.String())
			row("", "expires "+c.NotAfter.Format("2006-01-02")+" "+expiry(c.NotAfter))
			continue
		}
		row("Subject", c.Subject.String())
		if len(c.DNSNames) > 0 {
			names := c.DNSNames
			more := ""
			if len(names) > 8 {
				more = fmt.Sprintf(" and %d more", len(names)-8)
				names = names[:8]
			}
			row("Names", strings.Join(names, ", ")+more)
		}
		row("Issuer", c.Issuer.String())
		row("Valid from", c.NotBefore.Format("2006-01-02 15:04 MST"))
		row("Expires", c.NotAfter.Format("2006-01-02 15:04 MST")+" "+expiry(c.NotAfter))
	}
	return b.String()
}

func msText(v float64) string {
	switch {
	case v >= 1000:
		return fmt.Sprintf("%.2f s", v/1000)
	case v >= 10:
		return fmt.Sprintf("%.0f ms", v)
	}
	return fmt.Sprintf("%.1f ms", v)
}

// expiry is "(in 120 days)" or "(EXPIRED 3 days ago)".
func expiry(at time.Time) string {
	d := time.Until(at)
	days := int(d.Hours() / 24)
	switch {
	case d < 0:
		return fmt.Sprintf("(EXPIRED %d days ago)", -days)
	case days < 1:
		return "(expires today)"
	case days == 1:
		return "(in 1 day)"
	}
	return fmt.Sprintf("(in %d days)", days)
}
