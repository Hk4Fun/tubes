package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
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
