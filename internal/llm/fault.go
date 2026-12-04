package llm

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Fault is a simulated provider failure. It replaces the network, so the
// client's real error handling runs and nothing is sent anywhere.
type Fault string

// The faults selectable with SKILLCOMPILER_LLM_FAULT.
const (
	FaultNone      Fault = ""
	FaultTimeout   Fault = "timeout"
	FaultRateLimit Fault = "ratelimit"
	FaultServer    Fault = "server"
	FaultInvalid   Fault = "invalid"
	FaultRefusal   Fault = "refusal"
)

// ParseFault checks a configured fault name.
func ParseFault(s string) (Fault, error) {
	switch f := Fault(s); f {
	case FaultNone, FaultTimeout, FaultRateLimit, FaultServer, FaultInvalid, FaultRefusal:
		return f, nil
	default:
		return FaultNone, fmt.Errorf("unknown fault %q (timeout, ratelimit, server, invalid, refusal)", s)
	}
}

// Transport returns a RoundTripper that always fails this way, or nil for
// FaultNone so the normal network transport is used.
func (f Fault) Transport() http.RoundTripper {
	if f == FaultNone {
		return nil
	}
	return faultTransport{fault: f, delay: 2 * time.Second}
}

type faultTransport struct {
	fault Fault
	delay time.Duration // how long a simulated timeout takes
}

// timeoutError satisfies net.Error, like a real network timeout.
type timeoutError struct{}

func (timeoutError) Error() string   { return "simulated timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

func (t faultTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		_ = req.Body.Close() // a RoundTripper must close the body
	}
	reply := func(status int, body string) *http.Response {
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}
	}

	switch t.fault {
	case FaultTimeout:
		select {
		case <-req.Context().Done():
		case <-time.After(t.delay):
		}
		return nil, timeoutError{}
	case FaultRateLimit:
		res := reply(http.StatusTooManyRequests, `{"error":{"type":"tokens"}}`)
		res.Header.Set("Retry-After", "60")
		return res, nil
	case FaultServer:
		return reply(http.StatusServiceUnavailable, `{"error":{"type":"server_error"}}`), nil
	case FaultInvalid:
		return reply(http.StatusOK, `{"choices":[{"finish_reason":"stop","message":{"content":"not JSON"}}]}`), nil
	case FaultRefusal:
		return reply(http.StatusOK, `{"choices":[{"finish_reason":"content_filter","message":{"content":""}}]}`), nil
	case FaultNone:
		fallthrough
	default:
		return nil, fmt.Errorf("no such fault %q", t.fault)
	}
}
