package main

import (
	"testing"

	"golang.org/x/crypto/ssh"
)

// dummyAuthMethods stands in for real auth methods so Finalize doesn't fall
// through to DefaultSSHAuthMethods, which dials the SSH agent socket and
// calls log.Fatal (os.Exit) if one isn't available.
var dummyAuthMethods = []ssh.AuthMethod{nil}

func TestSSHFinalize(t *testing.T) {
	t.Run("defaults name from user and hostname", func(t *testing.T) {
		s := &SSH{User: "alice", Hostname: "example.com", AuthMethods: dummyAuthMethods}
		s.Finalize()

		if want := "alice@example.com"; s.Name != want {
			t.Errorf("Name = %q, want %q", s.Name, want)
		}
		if s.Port == nil || *s.Port != 22 {
			t.Errorf("Port = %v, want pointer to 22", s.Port)
		}
	})

	t.Run("includes port in default name when set", func(t *testing.T) {
		port := 2200
		s := &SSH{User: "alice", Hostname: "example.com", Port: &port, AuthMethods: dummyAuthMethods}
		s.Finalize()

		if want := "alice@example.com:2200"; s.Name != want {
			t.Errorf("Name = %q, want %q", s.Name, want)
		}
		if s.Port != &port {
			t.Error("Port should not be replaced when already set")
		}
	})

	t.Run("preserves already-set name and auth methods", func(t *testing.T) {
		s := &SSH{Name: "custom", User: "alice", Hostname: "example.com", AuthMethods: dummyAuthMethods}
		s.Finalize()

		if s.Name != "custom" {
			t.Errorf("Name = %q, want %q", s.Name, "custom")
		}
		if len(s.AuthMethods) != len(dummyAuthMethods) {
			t.Errorf("AuthMethods replaced unexpectedly: %v", s.AuthMethods)
		}
	})
}
