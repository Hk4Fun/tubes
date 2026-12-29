package main

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/net/proxy"
)

// Smoke tests run the real stack end-to-end, minus the systray GUI (which
// needs a desktop session): an in-process SSH server, a real SSH handshake,
// and traffic through the tunnel, SOCKS5, and HTTP-proxy paths. Unit tests
// elsewhere stand in for the dialer; these exercise the actual wiring.

const smokeTimeout = 10 * time.Second

// smokeDirectMsg is the direct-tcpip channel-open payload (RFC 4254 §7.2),
// mirroring x/crypto/ssh's unexported channelOpenDirectMsg so the in-process
// server can parse what Client.Dial sends.
type smokeDirectMsg struct {
	Raddr string
	Rport uint32
	Laddr string
	Lport uint32
}

// freePort reserves a loopback port by listening on it and closing it right
// away. Small race with other processes; acceptable for a smoke test.
func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserving port: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close() //nolint:errcheck // teardown
	return port
}

// waitForPort polls addr until something accepts a connection, or fails the
// test after smokeTimeout.
func waitForPort(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(smokeTimeout)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp", addr, 250*time.Millisecond)
		if err == nil {
			c.Close() //nolint:errcheck // teardown
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("port %s never came up", addr)
}

// smokeSSHServer starts an in-process SSH server that accepts publickey auth
// for clientPub and forwards direct-tcpip channels like a real sshd. It
// returns the listen address and a cleanup func.
func smokeSSHServer(t *testing.T, clientPub ssh.PublicKey) (addr string, closeFn func()) {
	t.Helper()

	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generating host key: %v", err)
	}
	hostSigner, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatalf("host key signer: %v", err)
	}

	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if !bytes.Equal(key.Marshal(), clientPub.Marshal()) {
				return nil, fmt.Errorf("unauthorized key")
			}
			return &ssh.Permissions{}, nil
		},
	}
	cfg.AddHostKey(hostSigner)

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listening: %v", err)
	}

	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close() //nolint:errcheck // teardown
				srv, chans, reqs, err := ssh.NewServerConn(c, cfg)
				if err != nil {
					return
				}
				defer srv.Close() //nolint:errcheck // teardown
				go ssh.DiscardRequests(reqs)
				for newCh := range chans {
					if newCh.ChannelType() != "direct-tcpip" {
						newCh.Reject(ssh.UnknownChannelType, "unsupported channel") //nolint:errcheck // best effort
						continue
					}
					go smokeForward(newCh)
				}
			}(c)
		}
	}()

	return l.Addr().String(), func() { l.Close() } //nolint:errcheck // teardown
}

// smokeForward accepts a direct-tcpip channel and pipes it to the requested
// address, like sshd does.
func smokeForward(newCh ssh.NewChannel) {
	var msg smokeDirectMsg
	if err := ssh.Unmarshal(newCh.ExtraData(), &msg); err != nil {
		newCh.Reject(ssh.ConnectionFailed, "bad payload: "+err.Error()) //nolint:errcheck // best effort
		return
	}
	ch, requests, err := newCh.Accept()
	if err != nil {
		return
	}
	go ssh.DiscardRequests(requests)

	target := net.JoinHostPort(msg.Raddr, strconv.FormatUint(uint64(msg.Rport), 10))
	conn, err := net.DialTimeout("tcp", target, smokeTimeout)
	if err != nil {
		ch.Close() //nolint:errcheck // teardown
		return
	}

	// Close both ends once either direction finishes.
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.Copy(ch, conn)
	}()
	_, _ = io.Copy(conn, ch)
	conn.Close() //nolint:errcheck // teardown
	<-done
	ch.Close() //nolint:errcheck // teardown
}

// echoRoundTrip writes "ping" to conn and checks that the echo server sends
// the same bytes back.
func echoRoundTrip(t *testing.T, conn net.Conn) {
	t.Helper()
	if err := conn.SetDeadline(time.Now().Add(smokeTimeout)); err != nil {
		t.Fatalf("setting deadline: %v", err)
	}
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatalf("writing ping: %v", err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("reading echo: %v", err)
	}
	if got := string(buf); got != "ping" {
		t.Errorf("echoed = %q, want %q", got, "ping")
	}
}

func TestSmokeEndToEnd(t *testing.T) {
	// TOFU pins host keys to knownHostsPath; point it at a temp file so the
	// test exercises TOFU without touching the real ~/.ssh/known_hosts.
	origPath := knownHostsPath
	knownHostsPath = filepath.Join(t.TempDir(), "known_hosts")
	t.Cleanup(func() { knownHostsPath = origPath })

	// Pinning fires a notification; stub it so the test doesn't shell out
	// to osascript.
	stubNotify(t)

	// Client key for publickey auth against the in-process SSH server.
	_, clientPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generating client key: %v", err)
	}
	clientSigner, err := ssh.NewSignerFromKey(clientPriv)
	if err != nil {
		t.Fatalf("client key signer: %v", err)
	}

	sshAddr, closeSSH := smokeSSHServer(t, clientSigner.PublicKey())
	defer closeSSH()
	sshPort, err := strconv.Atoi(sshAddr[strings.LastIndexByte(sshAddr, ':')+1:])
	if err != nil {
		t.Fatalf("parsing SSH server port from %q: %v", sshAddr, err)
	}

	echoAddr, closeEcho := newEchoServer(t)
	defer closeEcho()
	echoPort, err := strconv.Atoi(echoAddr[strings.LastIndexByte(echoAddr, ':')+1:])
	if err != nil {
		t.Fatalf("parsing echo server port from %q: %v", echoAddr, err)
	}

	// "Far side" HTTP backend, reachable only through the SSH connection.
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Smoke", "yes")
		fmt.Fprint(w, "hello from the far side") //nolint:errcheck // test backend
	}))
	defer backend.Close()

	s := &SSH{
		User:        "smoke",
		Hostname:    "127.0.0.1",
		Port:        IntPtr(sshPort),
		AuthMethods: []ssh.AuthMethod{ssh.PublicKeys(clientSigner)},
	}
	s.Finalize()

	t.Run("SSH handshake", func(t *testing.T) {
		if err := s.Connect(); err != nil {
			t.Fatalf("Connect: %v", err)
		}
		if s.Client == nil {
			t.Fatal("Client is nil after Connect")
		}
	})
	defer s.Close()

	t.Run("tunnel", func(t *testing.T) {
		tunPort := freePort(t)
		tun := &Tunnel{Port: tunPort, RemotePort: IntPtr(echoPort), SSH: s}
		tun.Finalize()
		go func() { _ = tun.Listen() }() // Listen blocks; errors are teardown noise
		waitForPort(t, fmt.Sprintf("127.0.0.1:%d", tunPort))

		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", tunPort), smokeTimeout)
		if err != nil {
			t.Fatalf("dialing tunnel: %v", err)
		}
		defer conn.Close() //nolint:errcheck // teardown
		echoRoundTrip(t, conn)

		tun.Close()
	})

	t.Run("SOCKS5", func(t *testing.T) {
		socksPort := freePort(t)
		p := &SOCKS5{Port: socksPort, SSH: s}
		p.Finalize()
		go func() { _ = p.Listen() }()
		waitForPort(t, fmt.Sprintf("127.0.0.1:%d", socksPort))

		dialer, err := proxy.SOCKS5("tcp", fmt.Sprintf("127.0.0.1:%d", socksPort), nil, proxy.Direct)
		if err != nil {
			t.Fatalf("SOCKS5 dialer: %v", err)
		}
		conn, err := dialer.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", echoPort))
		if err != nil {
			t.Fatalf("dialing through SOCKS5: %v", err)
		}
		defer conn.Close() //nolint:errcheck // teardown
		echoRoundTrip(t, conn)

		p.Close()
	})

	t.Run("HTTP proxy over SOCKS5", func(t *testing.T) {
		httpPort := freePort(t)
		p := &SOCKS5{Port: freePort(t), HTTP: strconv.Itoa(httpPort), SSH: s}
		p.Finalize()
		go func() { _ = p.Listen() }()
		waitForPort(t, fmt.Sprintf("127.0.0.1:%d", httpPort))

		proxyURL, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", httpPort))
		if err != nil {
			t.Fatalf("parsing proxy URL: %v", err)
		}
		client := &http.Client{
			Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
			Timeout:   smokeTimeout,
		}

		// Plain HTTP forwarding: proxy → SOCKS5 → SSH → backend.
		resp, err := client.Get(backend.URL + "/path")
		if err != nil {
			t.Fatalf("GET through proxy: %v", err)
		}
		defer resp.Body.Close() //nolint:errcheck // teardown
		if resp.StatusCode != http.StatusOK {
			t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusOK)
		}
		if got := resp.Header.Get("X-Smoke"); got != "yes" {
			t.Errorf("X-Smoke header = %q, want %q", got, "yes")
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("reading body: %v", err)
		}
		if got := string(body); got != "hello from the far side" {
			t.Errorf("body = %q, want %q", got, "hello from the far side")
		}

		// CONNECT tunneling: proxy → SOCKS5 → SSH → echo server.
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", httpPort), smokeTimeout)
		if err != nil {
			t.Fatalf("dialing HTTP proxy: %v", err)
		}
		defer conn.Close() //nolint:errcheck // teardown
		if _, err := fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", echoAddr, echoAddr); err != nil {
			t.Fatalf("writing CONNECT: %v", err)
		}
		br := bufio.NewReader(conn)
		connectResp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
		if err != nil {
			t.Fatalf("reading CONNECT response: %v", err)
		}
		if connectResp.StatusCode != http.StatusOK {
			t.Fatalf("CONNECT status = %d, want %d", connectResp.StatusCode, http.StatusOK)
		}
		echoRoundTrip(t, conn)

		p.Close()
	})
}
