package main

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// testHostKey generates a fresh ed25519 key to stand in for a server host
// key.
func testHostKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generating key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	return signer.PublicKey()
}

// smokeRemoteAddr is a stand-in remote address; knownhosts only uses it as a
// fallback when the dial address has no hostname.
var smokeRemoteAddr = &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 22}

func TestTOFUHostKeyCallback(t *testing.T) {
	// Pinning fires a notification; stub it so tests don't shell out to
	// osascript (and so the pin test can assert on it).
	calls := stubNotify(t)

	key1 := testHostKey(t)
	key2 := testHostKey(t)

	t.Run("unknown host is pinned and accepted", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "known_hosts")
		cb, err := tofuHostKeyCallback(path)
		if err != nil {
			t.Fatalf("tofuHostKeyCallback: %v", err)
		}
		if err := cb("example.com:2200", smokeRemoteAddr, key1); err != nil {
			t.Fatalf("first connect: %v", err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading known_hosts: %v", err)
		}
		if !strings.Contains(string(data), "[example.com]:2200") {
			t.Errorf("known_hosts = %q, want it to contain [example.com]:2200", data)
		}
		if len(*calls) == 0 || !strings.Contains((*calls)[len(*calls)-1], "pinned a new host key") {
			t.Errorf("pinning did not notify: %v", *calls)
		}
	})

	t.Run("known host with same key is accepted", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "known_hosts")
		cb, err := tofuHostKeyCallback(path)
		if err != nil {
			t.Fatalf("tofuHostKeyCallback: %v", err)
		}
		if err := cb("example.com:2200", smokeRemoteAddr, key1); err != nil {
			t.Fatalf("first connect: %v", err)
		}
		// A second callback re-reads the file, like a fresh Connect.
		cb2, err := tofuHostKeyCallback(path)
		if err != nil {
			t.Fatalf("tofuHostKeyCallback: %v", err)
		}
		if err := cb2("example.com:2200", smokeRemoteAddr, key1); err != nil {
			t.Errorf("reconnect with same key: %v", err)
		}
	})

	t.Run("known host with different key is rejected", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "known_hosts")
		cb, err := tofuHostKeyCallback(path)
		if err != nil {
			t.Fatalf("tofuHostKeyCallback: %v", err)
		}
		if err := cb("example.com:2200", smokeRemoteAddr, key1); err != nil {
			t.Fatalf("first connect: %v", err)
		}
		err = cb("example.com:2200", smokeRemoteAddr, key2)
		if err == nil {
			t.Fatal("expected mismatch to be rejected")
		}
		if !strings.Contains(err.Error(), "mismatch") {
			t.Errorf("error = %v, want a mismatch error", err)
		}
		// The rejected key must not have been pinned.
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading known_hosts: %v", err)
		}
		if strings.Contains(string(data), base64.StdEncoding.EncodeToString(key2.Marshal())) {
			t.Error("mismatched key was appended to known_hosts")
		}
	})

	t.Run("default port is stored bare", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "known_hosts")
		cb, err := tofuHostKeyCallback(path)
		if err != nil {
			t.Fatalf("tofuHostKeyCallback: %v", err)
		}
		if err := cb("example.com:22", smokeRemoteAddr, key1); err != nil {
			t.Fatalf("connect: %v", err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading known_hosts: %v", err)
		}
		if !strings.HasPrefix(string(data), "example.com ") {
			t.Errorf("known_hosts = %q, want bare hostname for port 22", data)
		}
	})

	t.Run("missing file and directory are created", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "sub", "known_hosts")
		cb, err := tofuHostKeyCallback(path)
		if err != nil {
			t.Fatalf("tofuHostKeyCallback: %v", err)
		}
		if err := cb("example.com:2200", smokeRemoteAddr, key1); err != nil {
			t.Fatalf("connect: %v", err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Errorf("known_hosts not created: %v", err)
		}
	})

	t.Run("empty path is an error", func(t *testing.T) {
		if _, err := tofuHostKeyCallback(""); err == nil {
			t.Error("expected error for empty path")
		}
	})
}

func ecdsaSigner(t *testing.T) ssh.Signer {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func TestPinPreservesFileWithoutTrailingNewline(t *testing.T) {
	stubNotify(t)
	path := filepath.Join(t.TempDir(), "known_hosts")
	oldKey, newKey := testHostKey(t), testHostKey(t)
	if err := os.WriteFile(path, []byte(knownhosts.Line([]string{"old.example.com"}, oldKey)), 0o600); err != nil {
		t.Fatal(err)
	}
	cb, err := tofuHostKeyCallback(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := cb("new.example.com:22", smokeRemoteAddr, newKey); err != nil {
		t.Fatalf("pinning new host: %v", err)
	}

	want := knownhosts.Line([]string{"old.example.com"}, oldKey) + "\n" +
		knownhosts.Line([]string{"new.example.com"}, newKey) + "\n"
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("known_hosts = %q, want %q", got, want)
	}
	if err := cb("old.example.com:22", smokeRemoteAddr, testHostKey(t)); err == nil {
		t.Error("existing host accepted a different key after a pin")
	}
}

func TestHostKeyAlgorithms(t *testing.T) {
	ed := testHostKey(t)
	rsaPriv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	rsaKey, err := ssh.NewPublicKey(&rsaPriv.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "known_hosts")
	data := strings.Join([]string{
		knownhosts.Line([]string{"ed.example.com"}, ed),
		knownhosts.Line([]string{"rsa.example.com:2200"}, rsaKey),
		knownhosts.Line([]string{knownhosts.HashHostname("hashed.example.com")}, ed),
		"@cert-authority " + knownhosts.Line([]string{"ca.example.com"}, ed),
	}, "\n") + "\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, path, address string
		want                []string // leading algorithms; nil means defaults
	}{
		{"pinned type first", path, "ed.example.com:22", []string{ssh.KeyAlgoED25519}},
		{"RSA uses SHA-2 first", path, "rsa.example.com:2200", []string{ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSA}},
		{"hashed hostname", path, "hashed.example.com:22", []string{ssh.KeyAlgoED25519}},
		{"other port is a different host", path, "rsa.example.com:22", nil},
		{"certificate authority", path, "ca.example.com:22", nil},
		{"unknown host", path, "other.example.com:22", nil},
		{"missing file", path + ".missing", "ed.example.com:22", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := hostKeyAlgorithms(tc.path, tc.address)
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == nil {
				if got != nil {
					t.Errorf("got %v, want nil", got)
				}
				return
			}
			if len(got) <= len(tc.want) || !slices.Equal(got[:len(tc.want)], tc.want) {
				t.Errorf("got %v, want %v followed by the rest", got, tc.want)
			}
		})
	}
}

// A server with several host keys must be asked for the type we pinned, and
// still be rejected if that key has changed.
func TestConnectToServerWithSeveralHostKeys(t *testing.T) {
	stubNotify(t)
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	edSigner, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{NoClientAuth: true}
	cfg.AddHostKey(ecdsaSigner(t))
	cfg.AddHostKey(edSigner)

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close() //nolint:errcheck // teardown
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				_, chans, reqs, err := ssh.NewServerConn(c, cfg)
				if err != nil {
					c.Close() //nolint:errcheck // teardown
					return
				}
				go ssh.DiscardRequests(reqs)
				for ch := range chans {
					ch.Reject(ssh.Prohibited, "test server") //nolint:errcheck // best effort
				}
			}()
		}
	}()

	connect := func(t *testing.T, pinned ssh.PublicKey) error {
		t.Helper()
		orig := knownHostsPath
		knownHostsPath = filepath.Join(t.TempDir(), "known_hosts")
		t.Cleanup(func() { knownHostsPath = orig })
		if err := appendKnownHost(knownHostsPath, l.Addr().String(), pinned); err != nil {
			t.Fatal(err)
		}
		s := &SSH{Name: "test", User: "test", Hostname: "127.0.0.1", Port: IntPtr(l.Addr().(*net.TCPAddr).Port)}
		err := s.Connect()
		if s.Client != nil {
			s.Client.Close() //nolint:errcheck // teardown
		}
		return err
	}

	t.Run("pinned key", func(t *testing.T) {
		if err := connect(t, edSigner.PublicKey()); err != nil {
			t.Errorf("Connect: %v", err)
		}
	})
	t.Run("changed key", func(t *testing.T) {
		err := connect(t, testHostKey(t))
		if err == nil || !strings.Contains(err.Error(), "mismatch") {
			t.Errorf("Connect = %v, want a mismatch error", err)
		}
	})
}
