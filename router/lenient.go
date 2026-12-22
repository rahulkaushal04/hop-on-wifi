package router

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"strconv"
	"strings"
	"time"
)

// lenientTransport is an HTTP transport for routers whose replies Go's own rejects, such as headers that run
// into the HTML with no blank line. It opens one connection per request.
type lenientTransport struct{ tls *tls.Config }

// RoundTrip implements http.RoundTripper.
func (l lenientTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	port := req.URL.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[req.URL.Scheme]
	}
	addr := net.JoinHostPort(req.URL.Hostname(), port)
	d := &net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	var err error
	if req.URL.Scheme == "https" {
		conn, err = (&tls.Dialer{NetDialer: d, Config: l.tls}).DialContext(req.Context(), "tcp", addr)
	} else {
		conn, err = d.DialContext(req.Context(), "tcp", addr)
	}
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if deadline, ok := req.Context().Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	req = req.Clone(req.Context())
	req.Close = true
	if err := req.Write(conn); err != nil {
		return nil, err
	}
	return readLenientResponse(bufio.NewReader(io.LimitReader(conn, 1<<20)), req)
}

// readLenientResponse parses a reply, treating the first line that starts with "<" as the
// start of the body if the blank line after the headers is missing.
func readLenientResponse(r *bufio.Reader, req *http.Request) (*http.Response, error) {
	status, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(status)
	if len(fields) < 2 || !strings.HasPrefix(fields[0], "HTTP/") {
		return nil, errors.New("not an HTTP reply")
	}
	code, err := strconv.Atoi(fields[1])
	if err != nil {
		return nil, errors.New("not an HTTP reply")
	}
	h := http.Header{}
	for {
		if next, err := r.Peek(1); err != nil || next[0] == '<' { // HTML has begun
			break
		}
		line, err := r.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		if line == "" || err != nil {
			break
		}
		if name, value, ok := strings.Cut(line, ":"); ok {
			h.Add(name, strings.TrimSpace(value))
		}
	}
	var src io.Reader = r
	if strings.EqualFold(h.Get("Transfer-Encoding"), "chunked") {
		src = httputil.NewChunkedReader(r)
	} else if n, err := strconv.ParseInt(h.Get("Content-Length"), 10, 64); err == nil && n >= 0 {
		src = io.LimitReader(r, n)
	}
	body, err := io.ReadAll(src)
	// Routers often drop the connection without a proper TLS goodbye; keep what arrived.
	if err != nil && !(errors.Is(err, io.ErrUnexpectedEOF) && len(body) > 0) {
		return nil, err
	}
	return &http.Response{StatusCode: code, Status: strings.TrimSpace(status), Header: h, Request: req,
		ContentLength: int64(len(body)), Body: io.NopCloser(bytes.NewReader(body))}, nil
}
