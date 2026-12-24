// Package grpcx: setiap panggilan membawa token internal. Isolasi jaringan adalah pagar
// pertama; token ini pagar kedua bila ada proses lain yang masuk ke jaringan.
package grpcx

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"log/slog"
	"net"
	"runtime/debug"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"tickketz/pkg/apperr"
)

const (
	tokenHeader  = "x-internal-token"
	pingInterval = 20 * time.Second
)

func NewServer(token string) *grpc.Server {
	return grpc.NewServer(
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{MinTime: pingInterval / 2, PermitWithoutStream: true}),
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.MaxRecvMsgSize(1<<20),
		grpc.ChainUnaryInterceptor(recoverPanic, authenticate(token), hideInternalErrors),
	)
}

func Serve(ctx context.Context, srv *grpc.Server) error {
	lis, err := (&net.ListenConfig{}).Listen(ctx, "tcp", ":9000")
	if err != nil {
		return fmt.Errorf("membuka port grpc: %w", err)
	}
	go func() {
		<-ctx.Done()
		srv.GracefulStop()
	}()
	return srv.Serve(lis)
}

func Dial(addr, token string) (*grpc.ClientConn, error) {
	// passthrough: nama dicari ulang setiap kali menyambung. Resolver DNS bawaan gRPC
	// menunggu sampai 2 menit setelah gagal berulang kali, jadi service yang lama mati
	// terlambat ditemukan saat hidup lagi.
	conn, err := grpc.NewClient("passthrough:///"+addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithPerRPCCredentials(tokenCredential(token)),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
		// Alamat yang sudah mati cepat ditinggalkan, dan sambungan yang putus tanpa
		// kabar ketahuan dalam hitungan detik.
		grpc.WithConnectParams(grpc.ConnectParams{
			Backoff:           backoff.Config{BaseDelay: 100 * time.Millisecond, Multiplier: 1.6, Jitter: 0.2, MaxDelay: 2 * time.Second},
			MinConnectTimeout: 2 * time.Second,
		}),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: pingInterval, Timeout: 3 * time.Second, PermitWithoutStream: true}),
		// Menunggu sambungan ulang sampai batas waktu pemanggil, supaya restart
		// singkat sebuah service tidak langsung terlihat sebagai error.
		grpc.WithDefaultCallOptions(grpc.WaitForReady(true)),
	)
	if err != nil {
		return nil, fmt.Errorf("menyiapkan client %s: %w", addr, err)
	}
	return conn, nil
}

type tokenCredential string

func (t tokenCredential) GetRequestMetadata(context.Context, ...string) (map[string]string, error) {
	return map[string]string{tokenHeader: string(t)}, nil
}

func (tokenCredential) RequireTransportSecurity() bool { return false }

// TokenMatches membandingkan rahasia tanpa membocorkan isinya lewat waktu proses.
func TokenMatches(got, want string) bool {
	g, w := sha256.Sum256([]byte(got)), sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(g[:], w[:]) == 1
}

func authenticate(token string) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		md, _ := metadata.FromIncomingContext(ctx)
		values := md.Get(tokenHeader)
		if token == "" || len(values) != 1 || !TokenMatches(values[0], token) {
			slog.WarnContext(ctx, "panggilan internal ditolak", "method", info.FullMethod)
			return nil, status.Error(codes.Unauthenticated, "token internal tidak valid")
		}
		return next(ctx, req)
	}
}

func hideInternalErrors(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
	res, err := next(ctx, req)
	if err == nil {
		return res, nil
	}
	st, known := apperr.ToStatus(err)
	if !known {
		slog.ErrorContext(ctx, "kesalahan internal", "method", info.FullMethod, "error", err)
	}
	return nil, st.Err()
}

func recoverPanic(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (res any, err error) {
	defer func() {
		if p := recover(); p != nil {
			slog.ErrorContext(ctx, "panic", "method", info.FullMethod, "panic", p, "stack", string(debug.Stack()))
			res, err = nil, status.Error(codes.Internal, "kesalahan internal")
		}
	}()
	return next(ctx, req)
}
