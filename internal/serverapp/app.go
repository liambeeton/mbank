package serverapp

import (
	"context"
	"log/slog"
	"net"

	"github.com/liambeeton/go-grpc-over-mtls/internal/bank"
	appconfig "github.com/liambeeton/go-grpc-over-mtls/internal/config"
	"github.com/liambeeton/go-grpc-over-mtls/internal/observability"
	"github.com/liambeeton/go-grpc-over-mtls/internal/transport"
	pbservice "github.com/liambeeton/go-grpc-over-mtls/pb/service"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

type App struct {
	grpcServer   grpcServer
	healthServer *health.Server
	metrics      *observability.Metrics
}

type grpcServer interface {
	GracefulStop()
	Serve(net.Listener) error
}

type Option func(*options)

type options struct {
	logger  *slog.Logger
	metrics *observability.Metrics
}

func WithLogger(logger *slog.Logger) Option {
	return func(opts *options) {
		opts.logger = logger
	}
}

func WithMetrics(metrics *observability.Metrics) Option {
	return func(opts *options) {
		opts.metrics = metrics
	}
}

func New(conf *appconfig.Config, appOptions ...Option) (*App, error) {
	opts := options{
		logger:  slog.Default(),
		metrics: observability.NewMetrics(),
	}
	for _, option := range appOptions {
		option(&opts)
	}

	serverOptions, err := transport.ServerOptions(conf)
	if err != nil {
		return nil, err
	}

	serverOptions = append(serverOptions, grpc.ChainUnaryInterceptor(
		observability.UnaryMetricsInterceptor(opts.metrics),
		observability.UnaryLoggingInterceptor(opts.logger),
	))

	s := grpc.NewServer(serverOptions...)
	pbservice.RegisterBankServiceServer(s, bank.NewService())

	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(s, healthServer)

	app := &App{
		grpcServer:   s,
		healthServer: healthServer,
		metrics:      opts.metrics,
	}
	app.setServingStatus(healthpb.HealthCheckResponse_SERVING)

	return app, nil
}

func (a *App) Serve(ctx context.Context, lis net.Listener) error {
	if ctx == nil {
		ctx = context.Background()
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- a.grpcServer.Serve(lis)
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		a.setServingStatus(healthpb.HealthCheckResponse_NOT_SERVING)
		a.grpcServer.GracefulStop()
		return <-serveErr
	}
}

func (a *App) setServingStatus(status healthpb.HealthCheckResponse_ServingStatus) {
	a.healthServer.SetServingStatus("", status)
	a.healthServer.SetServingStatus(pbservice.BankService_ServiceDesc.ServiceName, status)
}

func (a *App) MetricsSnapshot() observability.Snapshot {
	return a.metrics.Snapshot()
}
