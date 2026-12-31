package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func TestReadConfigMissingFile(t *testing.T) {
	// A missing config file is fine — defaults apply.
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.SetConfigName("tubes")
	viper.AddConfigPath(t.TempDir())

	if err := readConfig(); err != nil {
		t.Fatalf("readConfig() with no config file: unexpected error: %v", err)
	}
}

func TestReadConfigMalformed(t *testing.T) {
	// A malformed config file must be reported, not silently ignored.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tubes.yaml"), []byte("ssh: [oops\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.SetConfigName("tubes")
	viper.AddConfigPath(dir)

	if err := readConfig(); err == nil {
		t.Fatal("readConfig() with malformed config: expected error, got nil")
	}
}

func TestSSHConfigsValid(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.SetConfigType("yaml")
	err := viper.ReadConfig(strings.NewReader(`
ssh:
  - user: testuser
    hostname: example.com
    port: 2222
`))
	if err != nil {
		t.Fatal(err)
	}

	sc, err := sshConfigs()
	if err != nil {
		t.Fatalf("sshConfigs(): unexpected error: %v", err)
	}
	if len(sc) != 1 {
		t.Fatalf("sshConfigs(): got %d entries, want 1", len(sc))
	}
	if sc[0].User != "testuser" || sc[0].Hostname != "example.com" {
		t.Errorf("sshConfigs(): got %+v, want user=testuser hostname=example.com", sc[0])
	}
	if sc[0].Port == nil || *sc[0].Port != 2222 {
		t.Errorf("sshConfigs(): got port %v, want 2222", sc[0].Port)
	}
}

func TestSSHConfigsMalformed(t *testing.T) {
	// A malformed "ssh" section must be reported, not silently yield zero tunnels.
	viper.Reset()
	t.Cleanup(viper.Reset)
	viper.SetConfigType("yaml")
	err := viper.ReadConfig(strings.NewReader(`
ssh: "not-a-list"
`))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := sshConfigs(); err == nil {
		t.Fatal("sshConfigs() with malformed ssh section: expected error, got nil")
	}
}
