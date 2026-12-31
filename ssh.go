package main

import (
	"fmt"
	"log/slog"
	"net"
	"os"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"github.com/getlantern/systray"
	"github.com/guildencrantz/tubes/internal/oslog"
)

type SSH struct {
	*ssh.Client
	Name        string
	User        string
	Hostname    string
	Port        *int
	Tunnels     []*Tunnel
	SOCKS5s     []*SOCKS5
	AuthMethods []ssh.AuthMethod
	menu        *systray.MenuItem
}

func (s *SSH) Finalize() {
	if s.Name == "" {
		var p string
		if s.Port != nil {
			p = fmt.Sprintf(":%d", *s.Port)
		}
		s.Name = fmt.Sprintf("%s@%s%s", s.User, s.Hostname, p)
	}

	if len(s.AuthMethods) == 0 {
		s.AuthMethods = DefaultSSHAuthMethods()
	}

	if s.Port == nil {
		s.Port = IntPtr(22)
	}
}

func (s *SSH) Connect() error {
	log := s.logger("Connect")
	hostKeyCallback, err := tofuHostKeyCallback(knownHostsPath)
	if err != nil {
		return err
	}
	addr := fmt.Sprintf("%s:%d", s.Hostname, *s.Port)
	hostKeyAlgos, err := hostKeyAlgorithms(knownHostsPath, addr)
	if err != nil {
		s.menuError(err)
		return err
	}
	cfg := &ssh.ClientConfig{
		Auth:              s.AuthMethods,
		HostKeyCallback:   hostKeyCallback, // TOFU: pin on first use, reject changes
		HostKeyAlgorithms: hostKeyAlgos,
		Timeout:           15 * time.Second, // TODO: Config
	}
	if s.User != "" {
		cfg.User = s.User
	}

	log.Debug("Dialing")
	client, err := ssh.Dial("tcp", addr, cfg) // FIXME: Why is `Timeout` not working when the connection comes in on the port directly? When the host is clicked it works, though?
	// Also might just be worth implementing: https://stackoverflow.com/questions/43116757/golang-ssh-dial-timeout
	if err != nil {
		s.menuError(err)
		return err
	}
	log.Debug("Connected")
	s.Client = client

	if s.menu != nil {
		s.menu.Check()
		// Clear any error state from a previous failed attempt.
		s.menu.SetTitle(s.Name)
		s.menu.SetTooltip("")
	}

	return nil
}

// menuError surfaces a connection failure in the menu: the item is
// unchecked, prefixed with a warning sign, and the error is shown as the
// tooltip. Without this, connection failures (including host key
// mismatches) are only visible in the logs.
func (s *SSH) menuError(err error) {
	notify("tubes: connection failed", s.Name+": "+err.Error())
	if s.menu == nil {
		return
	}
	s.menu.Uncheck()
	s.menu.SetTitle("⚠ " + s.Name)
	s.menu.SetTooltip(err.Error())
}

func (s *SSH) NewSession() (*ssh.Session, error) {
	if s.Client == nil {
		if err := s.Connect(); err != nil {
			return nil, err
		}
	}
	return s.Client.NewSession()
}

// Dial connects to network, address (first creating the SSH client if it hasn't been created yet).
func (s *SSH) Dial(network, address string) (net.Conn, error) {
	log := s.logger("Dial")
	if s.Client == nil {
		if err := s.Connect(); err != nil {
			return nil, err
		}
	}

	log.With("network", network, "address", address).Debug("Dialing")
	return s.Client.Dial(network, address)
}

func (s *SSH) Tunnel() error {
	log := s.logger("Tunnel")

	for _, t := range s.Tunnels {
		t.SSH = s
		t.Finalize()
		// Log the name, not the struct: Tunnel holds an *SSH back-pointer, so
		// the whole value is cyclic and won't serialize cleanly.
		log.With("tunnel", t.Name).Debug("tunnel")
		go func() {
			if err := t.Listen(); err != nil { //nolint:staticcheck // defensive: Listen never returns nil today
				log.Error("tunnel listen failed", "error", err)
			}
		}()
	}

	for _, p := range s.SOCKS5s {
		p.SSH = s
		p.Finalize()
		// Log the name, not the struct: SOCKS5 holds an *SSH back-pointer.
		log.With("SOCKS5", p.Name).Debug("SOCKS5")
		go func() {
			if err := p.Listen(); err != nil { //nolint:staticcheck // defensive: Listen never returns nil today
				log.Error("SOCKS5 listen failed", "error", err)
			}
		}()
	}

	return nil
}

func (s *SSH) Close() {
	log := s.logger("Close")
	log.Warn("Closing")
	defer log.Info("Closed")
	for _, t := range s.Tunnels {
		t.Close()
	}

	for _, p := range s.SOCKS5s {
		p.Close()
	}

	if s.Client != nil {
		s.Client.Close() //nolint:errcheck // teardown
	}

	if s.menu != nil {
		// No remove?
		s.menu.Hide()
	}
}

func (s *SSH) systray() {
	systray.AddSeparator()
	s.menu = systray.AddMenuItem(s.Name, "")
	go s.handleClicks()
	for _, t := range s.Tunnels {
		t.systray()
	}

	for _, p := range s.SOCKS5s {
		p.systray()
	}
}

func (s *SSH) logger(method string) *slog.Logger {
	return componentLogger(oslog.CategorySSH).With("type", "SSH", "method", method, "ssh hostname", s.Hostname, "ssh port", *s.Port)
}

func (s *SSH) handleClicks() {
	log := s.logger("handleClicks")
	for range s.menu.ClickedCh {
		if s.menu.Checked() {
			log.Info("Disconnecting")
			s.Client.Close() //nolint:errcheck // teardown
			s.Client = nil
			s.menu.Uncheck()
		} else {
			if err := s.Connect(); err != nil {
				log.Error("Unable to connect", "error", err)
			}
		}
	}
}

func DefaultSSHAuthMethods() []ssh.AuthMethod {
	addr := os.Getenv("SSH_AUTH_SOCK")
	log := componentLogger(oslog.CategorySSH).With("function", "DefaultSSHAuthMethods", "SSH_AUTH_SOCK", addr)

	sock, err := net.Dial("unix", addr)
	if err != nil {
		fatal(log, "Unable to connect to ssh agent", "error", err)
	}

	agent := agent.NewClient(sock)
	signers, err := agent.Signers()
	if err != nil {
		fatal(log, "Unable to get SSH Agent signers", "error", err)
	}

	// TODO: It'd be nice if the auths could be updated, especially if it could happen on failure rather than relying on timed polling.
	return []ssh.AuthMethod{ssh.PublicKeys(signers...)}
}
