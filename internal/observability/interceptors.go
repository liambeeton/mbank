package observability

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

func UnaryMetricsInterceptor(metrics *Metrics) grpc.UnaryServerInterceptor {
	if metrics == nil {
		return func(ctx context.Context, req interface{}, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
			return handler(ctx, req)
		}
	}

	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		start := time.Now()
		metrics.Start(info.FullMethod)

		resp, err := handler(ctx, req)

		metrics.Finish(info.FullMethod, status.Code(err), time.Since(start))
		return resp, err
	}
}

func UnaryLoggingInterceptor(logger *slog.Logger) grpc.UnaryServerInterceptor {
	if logger == nil {
		logger = slog.Default()
	}

	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		start := time.Now()
		resp, err := handler(ctx, req)

		code := status.Code(err)
		level := slog.LevelError
		switch code {
		case codes.OK, codes.NotFound, codes.AlreadyExists, codes.InvalidArgument, codes.FailedPrecondition:
			level = slog.LevelInfo
		case codes.Canceled, codes.DeadlineExceeded, codes.Unavailable:
			level = slog.LevelWarn
		}

		attrs := []any{
			"grpc.method", info.FullMethod,
			"grpc.code", code.String(),
			"grpc.duration", time.Since(start),
		}

		if p, ok := peer.FromContext(ctx); ok && p.Addr != nil {
			attrs = append(attrs, "net.peer.address", p.Addr.String())
		}

		logger.Log(ctx, level, "grpc request completed", attrs...)
		return resp, err
	}
}
