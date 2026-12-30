package main

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"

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

// hostKeyAlgorithms returns the host key algorithms to offer when connecting
// to address, putting the types already pinned in path first. A server can
// have several host keys; without this it may present a type we haven't
// pinned, which looks like a key mismatch.
//
// The other algorithms stay in the list so that a server that has dropped its
// pinned key still gets a mismatch error rather than a failed negotiation.
//
// It returns nil, meaning the library defaults, if the host is unknown or is
// trusted through a @cert-authority line (the defaults prefer certificates).
func hostKeyAlgorithms(path, address string) ([]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	check, err := knownhosts.New(path)
	if err != nil {
		return nil, err
	}

	// knownhosts has no lookup, but checking a key that can't match returns
	// every key it has for the host.
	var keyErr *knownhosts.KeyError
	if err := check(address, &net.TCPAddr{}, noKey{}); !errors.As(err, &keyErr) {
		return nil, err
	}
	if len(keyErr.Want) == 0 {
		return nil, nil
	}

	lines := bytes.Split(data, []byte("\n"))
	var algos []string
	for _, k := range keyErr.Want {
		if k.Line <= len(lines) && bytes.HasPrefix(bytes.TrimSpace(lines[k.Line-1]), []byte("@cert-authority")) {
			return nil, nil
		}
		if t := k.Key.Type(); t == ssh.KeyAlgoRSA {
			// One RSA key can sign with any of these; prefer SHA-2.
			algos = append(algos, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSA)
		} else {
			algos = append(algos, t)
		}
	}
	for _, a := range ssh.SupportedAlgorithms().HostKeys {
		if !slices.Contains(algos, a) {
			algos = append(algos, a)
		}
	}
	return algos, nil
}

// noKey is a placeholder ssh.PublicKey that matches no real key.
type noKey struct{}

func (noKey) Type() string                        { return "none" }
func (noKey) Marshal() []byte                     { return nil }
func (noKey) Verify([]byte, *ssh.Signature) error { return errors.New("placeholder key") }

// appendKnownHost adds a host key line to path, creating the file (and its
// directory) if needed. If the file doesn't end in a newline it adds one first,
// so the new entry doesn't corrupt the last one.
func appendKnownHost(path, address string, key ssh.PublicKey) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck // best-effort close after write

	line := knownhosts.Line([]string{address}, key) + "\n"
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if fi.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, fi.Size()-1); err != nil {
			return err
		}
		if last[0] != '\n' {
			line = "\n" + line
		}
	}
	if _, err := f.WriteString(line); err != nil {
		return err
	}
	return nil
}
