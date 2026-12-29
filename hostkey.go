package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// knownHostsPath is the file TOFU pins host keys to (~/.ssh/known_hosts).
// A var so tests can point it at a temp file.
var knownHostsPath = defaultKnownHostsPath()

func defaultKnownHostsPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".ssh", "known_hosts")
}

// tofuHostKeyCallback returns an ssh.HostKeyCallback implementing
// trust-on-first-use: an unknown host's key is pinned to path and accepted;
// a known host presenting a different key is rejected. Keys are never
// updated automatically — a mismatch must be resolved by the user (as with
// OpenSSH's StrictHostKeyChecking=accept-new, but without the silent
// re-pinning).
//
// A missing known_hosts file is treated as empty (everything unknown), and
// is created on first pin. The file is re-read on every call so a callback
// instance never works from a stale keyring.
func tofuHostKeyCallback(path string) (ssh.HostKeyCallback, error) {
	if path == "" {
		return nil, errors.New("no known_hosts path available")
	}

	return func(address string, remote net.Addr, key ssh.PublicKey) error {
		inner, err := knownhosts.New(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if inner != nil {
			err := inner(address, remote, key)
			var keyErr *knownhosts.KeyError
			if !errors.As(err, &keyErr) || len(keyErr.Want) != 0 {
				// Known host with a different key (Want non-empty), a
				// revoked key, or a parse error: reject. Never re-pin.
				return err
			}
		}
		// Host unknown: pin the key, then accept. Line normalizes the
		// address ([host]:port for non-22, bare host for 22).
		if err := appendKnownHost(path, address, key); err != nil {
			return fmt.Errorf("host key not pinned: %w", err)
		}
		// First contact with this host: tell the user, since the pin is
		// what makes later mismatches detectable.
		notify("tubes: pinned a new host key", address+" — first connection, key saved to known_hosts")
		return nil
	}, nil
}

// appendKnownHost adds a host key line to path, creating the file (and its
// directory) if needed.
func appendKnownHost(path, address string, key ssh.PublicKey) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // best-effort close after write

	line := knownhosts.Line([]string{address}, key)
	if _, err := f.WriteString(line + "\n"); err != nil {
		return err
	}
	return nil
}
