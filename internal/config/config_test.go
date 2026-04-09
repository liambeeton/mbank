package config

import (
	"strings"
	"testing"
)

func TestParseDefaultsTLSEnabledToTrue(t *testing.T) {
	t.Setenv("CA_FILE", "/tmp/ca.crt")
	t.Setenv("CERT_FILE", "/tmp/server.crt")
	t.Setenv("KEY_FILE", "/tmp/server.key")

	conf, err := parse(ModeServer, []string{})
	if err != nil {
		t.Fatalf("parse() returned error: %v", err)
	}
	if !conf.TLSEnabled {
		t.Fatal("parse() TLSEnabled = false, want true")
	}
}

func TestParseAllowsEnvToDisableTLS(t *testing.T) {
	t.Setenv("HOST", "localhost")
	t.Setenv("TLS_ENABLED", "false")

	conf, err := parse(ModeClient, []string{})
	if err != nil {
		t.Fatalf("parse() returned error: %v", err)
	}
	if conf.TLSEnabled {
		t.Fatal("parse() TLSEnabled = true, want false")
	}
}

func TestValidateClientRequiresHost(t *testing.T) {
	conf := &Config{
		Port:       8443,
		TLSEnabled: false,
	}

	err := conf.validate(ModeClient)
	if err == nil || !strings.Contains(err.Error(), "host must be set") {
		t.Fatalf("validate() error = %v, want host validation error", err)
	}
}

func TestValidateTLSEnabledRequiresFiles(t *testing.T) {
	conf := &Config{
		Host:       "localhost",
		Port:       8443,
		TLSEnabled: true,
	}

	err := conf.validate(ModeClient)
	if err == nil || !strings.Contains(err.Error(), "ca-file must be set") {
		t.Fatalf("validate() error = %v, want ca-file validation error", err)
	}
}

func TestValidateTLSDisabledAllowsMissingFiles(t *testing.T) {
	conf := &Config{
		Host:       "localhost",
		Port:       8443,
		TLSEnabled: false,
	}

	if err := conf.validate(ModeClient); err != nil {
		t.Fatalf("validate() returned error: %v", err)
	}
}

func TestAddressFormatsEmptyServerHost(t *testing.T) {
	conf := &Config{
		Port: 8443,
	}

	if got, want := conf.Address(), ":8443"; got != want {
		t.Fatalf("Address() = %q, want %q", got, want)
	}
}
