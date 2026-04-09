package serverapp_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	appconfig "github.com/liambeeton/go-grpc-over-mtls/internal/config"
	"github.com/liambeeton/go-grpc-over-mtls/internal/observability"
	"github.com/liambeeton/go-grpc-over-mtls/internal/serverapp"
	"github.com/liambeeton/go-grpc-over-mtls/internal/transport"
	"github.com/liambeeton/go-grpc-over-mtls/pb/message"
	pbservice "github.com/liambeeton/go-grpc-over-mtls/pb/service"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"log/slog"
)

func TestMTLSRoundTrip(t *testing.T) {
	paths := writeCertificates(t)
	address, stop, _ := startTestServer(t, &appconfig.Config{
		TLSEnabled: true,
		CaFile:     paths.caCertFile,
		CertFile:   paths.serverCertFile,
		KeyFile:    paths.serverKeyFile,
	})
	defer stop()

	clientConn := newTestConn(t, address, &appconfig.Config{
		Host:       "localhost",
		Port:       mustPort(t, address),
		TLSEnabled: true,
		CaFile:     paths.caCertFile,
		CertFile:   paths.clientCertFile,
		KeyFile:    paths.clientKeyFile,
	})
	client := pbservice.NewBankServiceClient(clientConn)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := client.CreateAccount(ctx, &message.CreateAccountRequest{AccountId: "12345"}); err != nil {
		t.Fatalf("CreateAccount() returned error: %v", err)
	}

	if _, err := client.Deposit(ctx, &message.DepositRequest{AccountId: "12345", AmountCents: 10000}); err != nil {
		t.Fatalf("Deposit() returned error: %v", err)
	}

	resp, err := client.GetBalance(ctx, &message.GetBalanceRequest{AccountId: "12345"})
	if err != nil {
		t.Fatalf("GetBalance() returned error: %v", err)
	}
	if got, want := resp.GetBalanceCents(), int64(10000); got != want {
		t.Fatalf("GetBalance() cents = %v, want %v", got, want)
	}
}

func TestHealthReportsServing(t *testing.T) {
	paths := writeCertificates(t)
	address, stop, _ := startTestServer(t, &appconfig.Config{
		TLSEnabled: true,
		CaFile:     paths.caCertFile,
		CertFile:   paths.serverCertFile,
		KeyFile:    paths.serverKeyFile,
	})
	defer stop()

	clientConn := newTestConn(t, address, &appconfig.Config{
		Host:       "localhost",
		Port:       mustPort(t, address),
		TLSEnabled: true,
		CaFile:     paths.caCertFile,
		CertFile:   paths.clientCertFile,
		KeyFile:    paths.clientKeyFile,
	})
	healthClient := healthpb.NewHealthClient(clientConn)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resp, err := healthClient.Check(ctx, &healthpb.HealthCheckRequest{Service: pbservice.BankService_ServiceDesc.ServiceName})
	if err != nil {
		t.Fatalf("Check() returned error: %v", err)
	}
	if got, want := resp.GetStatus(), healthpb.HealthCheckResponse_SERVING; got != want {
		t.Fatalf("Check() status = %v, want %v", got, want)
	}
}

func TestMetricsCaptureRPCCounts(t *testing.T) {
	metrics := observability.NewMetrics()
	address, stop, app := startTestServer(
		t,
		&appconfig.Config{TLSEnabled: false},
		serverapp.WithMetrics(metrics),
	)
	defer stop()

	clientConn := newTestConn(t, address, &appconfig.Config{
		Host:       "127.0.0.1",
		Port:       mustPort(t, address),
		TLSEnabled: false,
	})
	client := pbservice.NewBankServiceClient(clientConn)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := client.CreateAccount(ctx, &message.CreateAccountRequest{AccountId: "12345"}); err != nil {
		t.Fatalf("CreateAccount() returned error: %v", err)
	}

	snapshot := app.MetricsSnapshot()
	method := snapshot.Methods[pbservice.BankService_CreateAccount_FullMethodName]
	if got, want := method.Started, int64(1); got != want {
		t.Fatalf("Started = %d, want %d", got, want)
	}
	if got, want := method.Completed, int64(1); got != want {
		t.Fatalf("Completed = %d, want %d", got, want)
	}
	if got, want := method.ByCode[codes.OK.String()], int64(1); got != want {
		t.Fatalf("OK count = %d, want %d", got, want)
	}
}

func TestLoggingInterceptorEmitsStructuredFields(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{}))

	address, stop, _ := startTestServer(
		t,
		&appconfig.Config{TLSEnabled: false},
		serverapp.WithLogger(logger),
	)
	defer stop()

	clientConn := newTestConn(t, address, &appconfig.Config{
		Host:       "127.0.0.1",
		Port:       mustPort(t, address),
		TLSEnabled: false,
	})
	client := pbservice.NewBankServiceClient(clientConn)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := client.CreateAccount(ctx, &message.CreateAccountRequest{AccountId: "12345"}); err != nil {
		t.Fatalf("CreateAccount() returned error: %v", err)
	}

	logOutput := buf.String()
	if !strings.Contains(logOutput, "grpc.method="+pbservice.BankService_CreateAccount_FullMethodName) {
		t.Fatalf("log output missing method field: %q", logOutput)
	}
	if !strings.Contains(logOutput, "grpc.code=OK") {
		t.Fatalf("log output missing grpc code: %q", logOutput)
	}
}

func TestMTLSRejectsMissingClientCertificate(t *testing.T) {
	paths := writeCertificates(t)
	address, stop, _ := startTestServer(t, &appconfig.Config{
		TLSEnabled: true,
		CaFile:     paths.caCertFile,
		CertFile:   paths.serverCertFile,
		KeyFile:    paths.serverKeyFile,
	})
	defer stop()

	certPool := x509.NewCertPool()
	caPEM, err := os.ReadFile(paths.caCertFile)
	if err != nil {
		t.Fatalf("ReadFile() returned error: %v", err)
	}
	if !certPool.AppendCertsFromPEM(caPEM) {
		t.Fatal("AppendCertsFromPEM() returned false")
	}

	conn, err := grpc.NewClient(
		address,
		grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
			RootCAs:    certPool,
			ServerName: "localhost",
			MinVersion: tls.VersionTLS13,
			MaxVersion: tls.VersionTLS13,
		})),
	)
	if err != nil {
		t.Fatalf("grpc.NewClient() returned error: %v", err)
	}
	defer func() {
		_ = conn.Close()
	}()

	client := pbservice.NewBankServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = client.CreateAccount(ctx, &message.CreateAccountRequest{AccountId: "12345"})
	if got, want := status.Code(err), codes.Unavailable; got != want {
		t.Fatalf("CreateAccount() code = %v, want %v, err = %v", got, want, err)
	}
}

func TestInsecureRoundTripWhenTLSDisabled(t *testing.T) {
	address, stop, _ := startTestServer(t, &appconfig.Config{TLSEnabled: false})
	defer stop()

	clientConn := newTestConn(t, address, &appconfig.Config{
		Host:       "127.0.0.1",
		Port:       mustPort(t, address),
		TLSEnabled: false,
	})
	client := pbservice.NewBankServiceClient(clientConn)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := client.CreateAccount(ctx, &message.CreateAccountRequest{AccountId: "12345"}); err != nil {
		t.Fatalf("CreateAccount() returned error: %v", err)
	}
}

func TestServerStopsAfterContextCancellation(t *testing.T) {
	address, stop, _ := startTestServer(t, &appconfig.Config{TLSEnabled: false})

	clientConn := newTestConn(t, address, &appconfig.Config{
		Host:       "127.0.0.1",
		Port:       mustPort(t, address),
		TLSEnabled: false,
	})
	client := pbservice.NewBankServiceClient(clientConn)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := client.CreateAccount(ctx, &message.CreateAccountRequest{AccountId: "12345"}); err != nil {
		t.Fatalf("CreateAccount() returned error: %v", err)
	}

	stop()

	_, err := client.GetBalance(ctx, &message.GetBalanceRequest{AccountId: "12345"})
	if got, want := status.Code(err), codes.Unavailable; got != want {
		t.Fatalf("GetBalance() after shutdown code = %v, want %v, err = %v", got, want, err)
	}
}

type certPaths struct {
	caCertFile     string
	serverCertFile string
	serverKeyFile  string
	clientCertFile string
	clientKeyFile  string
}

func startTestServer(t *testing.T, conf *appconfig.Config, options ...serverapp.Option) (string, func(), *serverapp.App) {
	t.Helper()

	app, err := serverapp.New(conf, options...)
	if err != nil {
		t.Fatalf("serverapp.New() returned error: %v", err)
	}

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() returned error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- app.Serve(ctx, lis)
	}()

	stop := func() {
		cancel()
		if err := <-done; err != nil {
			t.Fatalf("Serve() returned error: %v", err)
		}
	}

	return lis.Addr().String(), stop, app
}

func newTestConn(t *testing.T, address string, conf *appconfig.Config) *grpc.ClientConn {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, err := transport.DialContext(ctx, address, conf)
	if err != nil {
		t.Fatalf("DialContext() returned error: %v", err)
	}
	t.Cleanup(func() {
		_ = conn.Close()
	})

	return conn
}

func mustPort(t *testing.T, address string) int {
	t.Helper()

	_, port, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatalf("SplitHostPort() returned error: %v", err)
	}

	parsed, err := strconv.Atoi(port)
	if err != nil {
		t.Fatalf("Atoi() returned error: %v", err)
	}

	return parsed
}

func writeCertificates(t *testing.T) certPaths {
	t.Helper()

	dir := t.TempDir()

	caKey, caCertDER, caCertPEM := createCA(t)
	serverCertPEM, serverKeyPEM := createSignedCert(t, caKey, caCertDER, false)
	clientCertPEM, clientKeyPEM := createSignedCert(t, caKey, caCertDER, true)

	return certPaths{
		caCertFile:     writePEM(t, dir, "ca.crt", caCertPEM),
		serverCertFile: writePEM(t, dir, "server.crt", serverCertPEM),
		serverKeyFile:  writePEM(t, dir, "server.key", serverKeyPEM),
		clientCertFile: writePEM(t, dir, "client.crt", clientCertPEM),
		clientKeyFile:  writePEM(t, dir, "client.key", clientKeyPEM),
	}
}

func createCA(t *testing.T) (*ecdsa.PrivateKey, *x509.Certificate, []byte) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey() returned error: %v", err)
	}

	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		SignatureAlgorithm:    x509.ECDSAWithSHA256,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("CreateCertificate() returned error: %v", err)
	}

	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("ParseCertificate() returned error: %v", err)
	}

	return key, cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func createSignedCert(t *testing.T, caKey *ecdsa.PrivateKey, caCert *x509.Certificate, client bool) ([]byte, []byte) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey() returned error: %v", err)
	}

	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serialNumber, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		t.Fatalf("rand.Int() returned error: %v", err)
	}

	template := &x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			CommonName: "localhost",
		},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		SignatureAlgorithm:    x509.ECDSAWithSHA256,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
	}

	if client {
		template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
		template.DNSNames = nil
		template.IPAddresses = nil
		template.Subject.CommonName = "test-client"
	}

	der, err := x509.CreateCertificate(rand.Reader, template, caCert, &key.PublicKey, caKey)
	if err != nil {
		t.Fatalf("CreateCertificate() returned error: %v", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyBytes, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatalf("MarshalECPrivateKey() returned error: %v", err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes})

	return certPEM, keyPEM
}

func writePEM(t *testing.T, dir, name string, content []byte) string {
	t.Helper()

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("WriteFile() returned error: %v", err)
	}

	return path
}
