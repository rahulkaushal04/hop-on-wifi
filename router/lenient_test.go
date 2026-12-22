package router

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// The real router answers a sign-in with headers that run straight into the HTML, with no blank line.
func TestReplyWithoutBlankLine(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		io.WriteString(conn, "HTTP/1.0 200 OK\r\nContent-type: text/html\r\nSet-Cookie: session=1\r\n"+
			"<!DOCTYPE html PUBLIC \"-//W3C//DTD\" \"http://www.w3.org/x.dtd\">\r\n"+
			"<html xmlns=\"http://www.w3.org/1999/xhtml\">\r\n"+string(body)+" cookie:"+r.Header.Get("Cookie"))
	}))
	defer ts.Close()

	c := newRouterClient(ts.URL)
	for _, want := range []string{"a=1", "cookie:session=1"} {
		page, err := c.fetchPage("/x", url.Values{"a": {"1"}})
		if err != nil || !strings.HasPrefix(page, "<!DOCTYPE") || !strings.Contains(page, want) {
			t.Fatal(want, err, page)
		}
	}
}
