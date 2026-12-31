package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
	"time"
)

func TestCopyHeader(t *testing.T) {
	src := http.Header{}
	src.Add("X-Foo", "1")
	src.Add("X-Foo", "2")
	src.Add("X-Bar", "3")

	dst := http.Header{}
	dst.Add("X-Bar", "existing")

	copyHeader(dst, src)

	if got := dst["X-Foo"]; !reflect.DeepEqual(got, []string{"1", "2"}) {
		t.Errorf("X-Foo = %v, want [1 2]", got)
	}
	if got := dst["X-Bar"]; !reflect.DeepEqual(got, []string{"existing", "3"}) {
		t.Errorf("X-Bar = %v, want [existing 3]", got)
	}
}

// fakeDialer ignores the requested address and connects to a fixed target,
// so tests can stand in for the real SOCKS5-backed dialer.
type fakeDialer struct {
	target string
	err    error
}

func (d fakeDialer) Dial(network, _ string) (net.Conn, error) {
	if d.err != nil {
		return nil, d.err
	}
	return net.Dial(network, d.target)
}

func TestHandleHTTP(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Test", "yes")
		w.WriteHeader(http.StatusTeapot)
		if _, err := w.Write([]byte("hello from backend")); err != nil {
			t.Errorf("writing backend response: %v", err)
		}
	}))
	defer backend.Close()

	p := &httProxy{dialer: fakeDialer{target: backend.Listener.Addr().String()}}
	proxy := httptest.NewServer(http.HandlerFunc(p.handleHTTP))
	defer proxy.Close()

	proxyURL, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatalf("parsing proxy URL: %v", err)
	}

	client := &http.Client{
		Transport: &http.Transport{
			Proxy: http.ProxyURL(proxyURL),
		},
	}

	resp, err := client.Get("http://example.com/foo")
	if err != nil {
		t.Fatalf("client.Get: %v", err)
	}
	defer resp.Body.Close() //nolint:errcheck // teardown

	if resp.StatusCode != http.StatusTeapot {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusTeapot)
	}
	if got := resp.Header.Get("X-Test"); got != "yes" {
		t.Errorf("X-Test header = %q, want %q", got, "yes")
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading body: %v", err)
	}
	if got := string(body); got != "hello from backend" {
		t.Errorf("body = %q, want %q", got, "hello from backend")
	}
}

func TestHandleHTTPDialerError(t *testing.T) {
	p := &httProxy{dialer: fakeDialer{err: fmt.Errorf("boom")}}
	proxy := httptest.NewServer(http.HandlerFunc(p.handleHTTP))
	defer proxy.Close()

	proxyURL, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatalf("parsing proxy URL: %v", err)
	}

	client := &http.Client{
		Transport: &http.Transport{
			Proxy: http.ProxyURL(proxyURL),
		},
	}

	resp, err := client.Get("http://example.com/foo")
	if err != nil {
		t.Fatalf("client.Get: %v", err)
	}
	defer resp.Body.Close() //nolint:errcheck // teardown

	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusServiceUnavailable)
	}
}

// newEchoServer starts a TCP server that echoes back whatever it receives, to
// stand in for a "remote" reachable through the tunnel.
func newEchoServer(t *testing.T) (addr string, closeFn func()) {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("starting echo server: %v", err)
	}

	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close() //nolint:errcheck // teardown
				// Copy errors are expected when the client disconnects.
				_, _ = io.Copy(c, c)
			}(c)
		}
	}()

	return l.Addr().String(), func() { l.Close() } //nolint:errcheck // teardown
}

func TestHandleTunneling(t *testing.T) {
	echoAddr, closeEcho := newEchoServer(t)
	defer closeEcho()

	p := &httProxy{dialer: fakeDialer{target: echoAddr}}
	proxy := httptest.NewServer(http.HandlerFunc(p.handleTunneling))
	defer proxy.Close()

	conn, err := net.Dial("tcp", proxy.Listener.Addr().String())
	if err != nil {
		t.Fatalf("dialing proxy: %v", err)
	}
	defer conn.Close() //nolint:errcheck // teardown
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("setting deadline: %v", err)
	}

	if _, err := fmt.Fprintf(conn, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n"); err != nil {
		t.Fatalf("writing CONNECT request: %v", err)
	}

	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatalf("reading CONNECT response: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("CONNECT status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	if _, err := conn.Write([]byte("hello")); err != nil {
		t.Fatalf("writing through tunnel: %v", err)
	}

	buf := make([]byte, 5)
	if _, err := io.ReadFull(br, buf); err != nil {
		t.Fatalf("reading echoed bytes: %v", err)
	}
	if got := string(buf); got != "hello" {
		t.Errorf("echoed = %q, want %q", got, "hello")
	}
}

func TestHandleTunnelingDialerError(t *testing.T) {
	p := &httProxy{dialer: fakeDialer{err: fmt.Errorf("boom")}}
	proxy := httptest.NewServer(http.HandlerFunc(p.handleTunneling))
	defer proxy.Close()

	conn, err := net.Dial("tcp", proxy.Listener.Addr().String())
	if err != nil {
		t.Fatalf("dialing proxy: %v", err)
	}
	defer conn.Close() //nolint:errcheck // teardown
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("setting deadline: %v", err)
	}

	if _, err := fmt.Fprintf(conn, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n"); err != nil {
		t.Fatalf("writing CONNECT request: %v", err)
	}

	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatalf("reading CONNECT response: %v", err)
	}
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusServiceUnavailable)
	}
}
