package main

import (
	"context"
	"testing"
)

func TestSOCKS5Finalize(t *testing.T) {
	t.Run("defaults name and bind", func(t *testing.T) {
		s := &SOCKS5{Port: 1080}
		s.Finalize()

		if want := "SOCKS5 1080"; s.Name != want {
			t.Errorf("Name = %q, want %q", s.Name, want)
		}
		if s.LocalBind != "127.0.0.1" {
			t.Errorf("LocalBind = %q, want %q", s.LocalBind, "127.0.0.1")
		}
	})

	t.Run("preserves already-set name and bind", func(t *testing.T) {
		s := &SOCKS5{Name: "custom", LocalBind: "0.0.0.0", Port: 1080}
		s.Finalize()

		if s.Name != "custom" {
			t.Errorf("Name = %q, want %q", s.Name, "custom")
		}
		if s.LocalBind != "0.0.0.0" {
			t.Errorf("LocalBind = %q, want %q", s.LocalBind, "0.0.0.0")
		}
	})

	t.Run("empty HTTP stays empty", func(t *testing.T) {
		s := &SOCKS5{Port: 1080}
		s.Finalize()

		if s.HTTP != "" {
			t.Errorf("HTTP = %q, want empty", s.HTTP)
		}
	})

	t.Run("full HTTP address is left untouched", func(t *testing.T) {
		s := &SOCKS5{Port: 1080, HTTP: "0.0.0.0:3128"}
		s.Finalize()

		if want := "0.0.0.0:3128"; s.HTTP != want {
			t.Errorf("HTTP = %q, want %q (unchanged)", s.HTTP, want)
		}
	})

	t.Run("bare port gets localhost prefix", func(t *testing.T) {
		s := &SOCKS5{Port: 1080, HTTP: "3128"}
		s.Finalize()

		if want := "127.0.0.1:3128"; s.HTTP != want {
			t.Errorf("HTTP = %q, want %q", s.HTTP, want)
		}
	})

	t.Run("non-numeric HTTP value panics", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil {
				t.Error("expected Finalize to panic on an unparseable HTTP address")
			}
		}()

		s := &SOCKS5{Port: 1080, HTTP: "not-a-port"}
		s.Finalize()
	})
}

// markerKey is a named context key type; an empty anonymous struct as a key
// can collide with keys defined elsewhere (staticcheck SA1029).
type markerKey struct{}

func TestEmptyResolverResolve(t *testing.T) {
	ctx := context.WithValue(context.Background(), markerKey{}, "marker")

	gotCtx, ip, err := (EmptyResolver{}).Resolve(ctx, "example.com")

	if gotCtx != ctx {
		t.Error("Resolve should return the context unchanged")
	}
	if ip != nil {
		t.Errorf("ip = %v, want nil", ip)
	}
	if err != nil {
		t.Errorf("err = %v, want nil", err)
	}
}
