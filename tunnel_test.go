package main

import (
	"io"
	"net"
	"testing"
	"time"
)

func TestTunnelFinalize(t *testing.T) {
	t.Run("defaults empty fields", func(t *testing.T) {
		tu := &Tunnel{Port: 2222}
		tu.Finalize()

		if tu.Name == "" {
			t.Error("Name should be defaulted, got empty string")
		}
		if tu.LocalBind != "127.0.0.1" {
			t.Errorf("LocalBind = %q, want %q", tu.LocalBind, "127.0.0.1")
		}
		if tu.RemoteBind != "127.0.0.1" {
			t.Errorf("RemoteBind = %q, want %q", tu.RemoteBind, "127.0.0.1")
		}
		if tu.RemotePort == nil || *tu.RemotePort != tu.Port {
			t.Errorf("RemotePort = %v, want pointer to %d", tu.RemotePort, tu.Port)
		}
	})

	t.Run("preserves already-set fields", func(t *testing.T) {
		rp := 4444
		tu := &Tunnel{
			Name:       "custom",
			LocalBind:  "0.0.0.0",
			RemoteBind: "10.0.0.1",
			Port:       2222,
			RemotePort: &rp,
		}
		tu.Finalize()

		if tu.Name != "custom" {
			t.Errorf("Name = %q, want %q", tu.Name, "custom")
		}
		if tu.LocalBind != "0.0.0.0" {
			t.Errorf("LocalBind = %q, want %q", tu.LocalBind, "0.0.0.0")
		}
		if tu.RemoteBind != "10.0.0.1" {
			t.Errorf("RemoteBind = %q, want %q", tu.RemoteBind, "10.0.0.1")
		}
		if tu.RemotePort != &rp {
			t.Error("RemotePort should not be replaced when already set")
		}
	})
}

func TestPlumb(t *testing.T) {
	deadline := time.Now().Add(5 * time.Second)

	a1, a2 := net.Pipe()
	b1, b2 := net.Pipe()
	for _, c := range []net.Conn{a1, a2, b1, b2} {
		if err := c.SetDeadline(deadline); err != nil {
			t.Fatalf("setting deadline: %v", err)
		}
	}

	plumb(a2, b2)

	go func() {
		if _, err := a1.Write([]byte("pong")); err != nil {
			t.Errorf("writing pong: %v", err)
		}
	}()
	buf := make([]byte, 4)
	if _, err := io.ReadFull(b1, buf); err != nil {
		t.Fatalf("reading a1->b1: %v", err)
	}
	if got := string(buf); got != "pong" {
		t.Errorf("a1->b1 = %q, want %q", got, "pong")
	}

	go func() {
		if _, err := b1.Write([]byte("ping")); err != nil {
			t.Errorf("writing ping: %v", err)
		}
	}()
	buf = make([]byte, 4)
	if _, err := io.ReadFull(a1, buf); err != nil {
		t.Fatalf("reading b1->a1: %v", err)
	}
	if got := string(buf); got != "ping" {
		t.Errorf("b1->a1 = %q, want %q", got, "ping")
	}

	// Closing one end should tear down both connections via plumb's shared sync.Once.
	a1.Close() //nolint:errcheck // teardown under test

	if _, err := b1.Read(make([]byte, 1)); err == nil {
		t.Error("expected b1 to be closed once a1 closed, but read succeeded")
	}
}
