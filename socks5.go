package main

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/armon/go-socks5"
	"github.com/getlantern/systray"
	"github.com/guildencrantz/tubes/internal/oslog"

	"context"
	"golang.org/x/net/proxy"
)

// EmptyResolver prevents DNS from resolving on the local machine, rather than over the SSH connection.
type EmptyResolver struct{}

func (EmptyResolver) Resolve(ctx context.Context, name string) (context.Context, net.IP, error) {
	return ctx, nil, nil
}

type SOCKS5 struct {
	Name      string
	LocalBind string
	Port      int
	Disabled  bool
	SSH       *SSH
	HTTP      string // Act as HTTP proxy, listinening on this address, routing traffic over the SOCKS5 connection. (if this string is just a port, 127.0.0.1 will be used as the address).
	httProxy  *httProxy
	local     net.Listener
	server    *socks5.Server
	menu      *systray.MenuItem
}

func (s *SOCKS5) Finalize() {
	if s.Name == "" {
		s.Name = fmt.Sprintf("SOCKS5 %d", s.Port)
	}

	if s.LocalBind == "" {
		s.LocalBind = "127.0.0.1"
	}

	if s.HTTP == "" || strings.Contains(s.HTTP, ":") { // HTTP is not set, or appears to be a full address (laziest of checks)
		return
	}

	if _, err := strconv.Atoi(s.HTTP); err != nil {
		panicLog(componentLogger(oslog.CategorySOCKS5).With("method", "SOCKS5.Finalise", "HTTP", s.HTTP), "Unable to parse HTTP proxy address")
	}

	s.HTTP = "127.0.0.1:" + s.HTTP
}

func (s *SOCKS5) Listen() (err error) { //nolint:staticcheck // blocks forever; only returns on error (intentional)
	log := componentLogger(oslog.CategorySOCKS5).With("method", "SOCKS5.Listen")

	if s.Disabled {
		return TunnelDisabledError{}
	}

	if s.local == nil {
		s.local, err = net.Listen("tcp", fmt.Sprintf("%s:%d", s.LocalBind, s.Port))
		if err != nil {
			return err
		}
	}

	if s.HTTP != "" && s.httProxy == nil {
		log.Info("Starting HTTP Proxy")
		dialer, err := proxy.SOCKS5("tcp", s.local.Addr().String(), nil, proxy.Direct)
		if err != nil {
			panicLog(log, "Unable to create SOCKS5 dialer", "error", err)
		}

		s.httProxy = &httProxy{
			Server: &http.Server{
				Addr: s.HTTP,
				// Route net/http server errors through our logger instead of
				// the stdlib log default (which ignores log.level).
				ErrorLog: httpErrorLog(),
			},
			dialer: dialer,
		}

		go func() {
			if err := s.httProxy.ListenAndServe(); err != nil {
				panicLog(log, "httProxy serve error", "error", err)
			}
		}()
	}

	for {
		c, err := s.local.Accept()
		if err != nil {
			return err
		}

		// Now I'm regretting how I'm handling the connections.
		// TODO: Tighten up connection management (besides all else Tunnel should default to making a direct connection, and using an external entity should be an override).
		if s.SSH != nil && s.SSH.Client == nil {
			if err := s.SSH.Connect(); err != nil {
				return err
			}
		}

		if s.server == nil {
			srv, err := socks5.New(
				&socks5.Config{
					Resolver: EmptyResolver{},
					Dial: func(ctx context.Context, n, a string) (net.Conn, error) {
						return s.SSH.Client.Dial(n, a)
					},
				},
			)
			if err != nil {
				panicLog(log, "Unable to create SOCKS5 server", "error", err)
			}

			s.server = srv
		}

		go func() {
			if err := s.server.ServeConn(c); err != nil {
				log.Error("Unable to serve connection", "error", err)
			}
		}()
	}
}

func (s *SOCKS5) systray() {
	s.menu = systray.AddMenuItem(s.Name, strconv.Itoa(s.Port))
	if !s.Disabled {
		s.menu.Check()
	}
	go s.handleClicks()
}

func (s *SOCKS5) handleClicks() {
	log := componentLogger(oslog.CategorySOCKS5).With("type", "SOCKS5", "method", "handleClicks")

	for range s.menu.ClickedCh {
		if s.Disabled {
			log.Info("Enabling tunnel")
			s.Disabled = false
			go func() {
				if err := s.Listen(); err != nil { //nolint:staticcheck // defensive: Listen never returns nil today
					log.Error("listen failed", "error", err)
				}
			}()
			s.menu.Check()
		} else {
			log.Warn("Disabling tunnel")
			s.Disabled = true
			if s.local != nil {
				s.local.Close() //nolint:errcheck // teardown
				s.local = nil
			}
			s.server = nil
			s.menu.Uncheck()
		}
	}
}

func (s *SOCKS5) Close() {
	log := s.logger("Close")
	log.Warn("Closing")
	defer log.Info("Closed")
	if s.local != nil {
		s.local.Close() //nolint:errcheck // teardown
	}

	if s.menu != nil {
		s.menu.Hide()
	}
}

func (s *SOCKS5) logger(method string) *slog.Logger {
	return componentLogger(oslog.CategorySOCKS5).With("type", "SOCKS5", "method", method, "LocalBind", s.LocalBind, "Port", s.Port)
}
