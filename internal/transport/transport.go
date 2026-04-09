package transport

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"

	appconfig "github.com/liambeeton/go-grpc-over-mtls/internal/config"

	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

func ServerOptions(c *appconfig.Config) ([]grpc.ServerOption, error) {
	if !c.TLSEnabled {
		return nil, nil
	}

	cred, err := newServerTLS(c)
	if err != nil {
		return nil, err
	}

	return []grpc.ServerOption{grpc.Creds(cred)}, nil
}

func ClientDialOptions(c *appconfig.Config) ([]grpc.DialOption, error) {
	if !c.TLSEnabled {
		return []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}, nil
	}

	cred, err := newClientTLS(c)
	if err != nil {
		return nil, err
	}

	return []grpc.DialOption{grpc.WithTransportCredentials(cred)}, nil
}

// DialContext eagerly establishes the client connection so CLI callers can fail
// fast with a useful transport error instead of timing out their first RPC.
func DialContext(ctx context.Context, target string, c *appconfig.Config) (*grpc.ClientConn, error) {
	dialOptions, err := ClientDialOptions(c)
	if err != nil {
		return nil, err
	}

	conn, err := grpc.NewClient(target, dialOptions...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to %s: %w", target, err)
	}

	if err := waitUntilReady(ctx, conn); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("failed to connect to %s: %w", target, err)
	}

	return conn, nil
}

func waitUntilReady(ctx context.Context, conn *grpc.ClientConn) error {
	for {
		state := conn.GetState()
		switch state {
		case connectivity.Ready:
			return nil
		case connectivity.Idle:
			conn.Connect()
		case connectivity.Shutdown:
			return fmt.Errorf("client connection shut down before becoming ready")
		}

		if !conn.WaitForStateChange(ctx, state) {
			return fmt.Errorf("client connection did not become ready from %s: %w", state, ctx.Err())
		}
	}
}

func newServerTLS(c *appconfig.Config) (credentials.TransportCredentials, error) {
	serverCert, err := tls.LoadX509KeyPair(c.CertFile, c.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load server certificate and key: %w", err)
	}

	certPool, err := loadCertPool(c.CaFile)
	if err != nil {
		return nil, err
	}

	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{serverCert},
		ClientCAs:    certPool,
		ClientAuth:   tls.RequireAndVerifyClientCert,
		MinVersion:   tls.VersionTLS13,
		MaxVersion:   tls.VersionTLS13,
	}

	return credentials.NewTLS(tlsConfig), nil
}

func newClientTLS(c *appconfig.Config) (credentials.TransportCredentials, error) {
	clientCert, err := tls.LoadX509KeyPair(c.CertFile, c.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load client certificate and key: %w", err)
	}

	certPool, err := loadCertPool(c.CaFile)
	if err != nil {
		return nil, err
	}

	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{clientCert},
		RootCAs:      certPool,
		ServerName:   c.Host,
		MinVersion:   tls.VersionTLS13,
		MaxVersion:   tls.VersionTLS13,
	}

	return credentials.NewTLS(tlsConfig), nil
}

func loadCertPool(path string) (*x509.CertPool, error) {
	trustedCert, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to load trusted certificate: %w", err)
	}

	certPool := x509.NewCertPool()
	if !certPool.AppendCertsFromPEM(trustedCert) {
		return nil, fmt.Errorf("failed to append trusted certificate to certificate pool")
	}

	return certPool, nil
}
