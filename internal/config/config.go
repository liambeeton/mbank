package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/jessevdk/go-flags"
)

type Mode string

const (
	ModeClient Mode = "client"
	ModeServer Mode = "server"
)

type Config struct {
	Host       string `long:"host" env:"HOST" default:"" description:"Server hostname for the client to dial, or bind address for the server. Leave empty on the server to listen on all interfaces"`
	Port       int    `long:"port" env:"PORT" default:"8080" description:"TCP port used by the gRPC server or the client connection target"`
	TLSEnabled bool   `long:"tls-enabled" env:"TLS_ENABLED" description:"Enable TLS for gRPC traffic. Defaults to true; when enabled, ca-file, cert-file, and key-file are all required"`
	CaFile     string `long:"ca-file" env:"CA_FILE" default:"" description:"Path to the PEM-encoded CA certificate used to verify the peer certificate"`
	KeyFile    string `long:"key-file" env:"KEY_FILE" default:"" description:"Path to the PEM-encoded private key presented by this process"`
	CertFile   string `long:"cert-file" env:"CERT_FILE" default:"" description:"Path to the PEM-encoded certificate presented by this process"`
}

func ParseClient() (*Config, error) {
	return parse(ModeClient, os.Args[1:])
}

func ParseServer() (*Config, error) {
	return parse(ModeServer, os.Args[1:])
}

func parse(mode Mode, args []string) (*Config, error) {
	conf := &Config{
		TLSEnabled: true,
	}
	parser := flags.NewParser(conf, flags.Default)
	if _, err := parser.ParseArgs(args); err != nil {
		return nil, fmt.Errorf("failed to parse %s config: %w", mode, err)
	}
	if err := conf.validate(mode); err != nil {
		return nil, fmt.Errorf("invalid %s config: %w", mode, err)
	}

	return conf, nil
}

func (c *Config) Address() string {
	return net.JoinHostPort(strings.TrimSpace(c.Host), strconv.Itoa(c.Port))
}

func (c *Config) validate(mode Mode) error {
	c.Host = strings.TrimSpace(c.Host)

	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("port must be between 1 and 65535")
	}

	if mode == ModeClient && c.Host == "" {
		return fmt.Errorf("host must be set")
	}

	if !c.TLSEnabled {
		return nil
	}

	if strings.TrimSpace(c.CaFile) == "" {
		return fmt.Errorf("ca-file must be set when tls-enabled=true")
	}
	if strings.TrimSpace(c.CertFile) == "" {
		return fmt.Errorf("cert-file must be set when tls-enabled=true")
	}
	if strings.TrimSpace(c.KeyFile) == "" {
		return fmt.Errorf("key-file must be set when tls-enabled=true")
	}

	return nil
}
