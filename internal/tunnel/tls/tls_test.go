package tls

import (
	"context"
	"errors"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

func TestEnsureCertAndPinVerification(t *testing.T) {
	t.Parallel()
	store := secretstest.New()

	certA, pinA, err := EnsureCert(t.Context(), store)
	if err != nil {
		t.Fatalf("EnsureCert(first) error = %v", err)
	}
	if pinA == "" {
		t.Fatal("EnsureCert returned empty pin")
	}

	// Second call must reuse the stored cert and return the identical pin.
	_, pinA2, err := EnsureCert(t.Context(), store)
	if err != nil {
		t.Fatalf("EnsureCert(second) error = %v", err)
	}
	if pinA2 != pinA {
		t.Fatalf("pin mismatch on reload: got %q, want %q", pinA2, pinA)
	}

	// Generate a different cert B for mismatch test.
	_, pinB, err := EnsureCert(t.Context(), secretstest.New())
	if err != nil {
		t.Fatalf("EnsureCert(B) error = %v", err)
	}
	if pinB == pinA {
		t.Fatal("expected distinct pins for distinct generated certs")
	}

	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer(grpc.Creds(ServerCredentials(certA)))
	go func() {
		if err := srv.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Error(err)
		}
	}()
	t.Cleanup(srv.Stop)

	dialWithPin := func(pin string) error {
		creds, err := ClientCredentials(pin)
		if err != nil {
			return err
		}
		conn, err := grpc.NewClient("passthrough:///bufnet",
			grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
				return lis.DialContext(ctx)
			}),
			grpc.WithTransportCredentials(creds),
		)
		if err != nil {
			return err
		}
		defer func() {
			if err := conn.Close(); err != nil {
				t.Error(err)
			}
		}()
		err = conn.Invoke(t.Context(), "/test.Ping/Ping", nil, nil)
		return err
	}

	// Matching pin passes TLS handshake and reaches gRPC server (Unimplemented).
	if err := dialWithPin(pinA); status.Code(err) != codes.Unimplemented {
		t.Fatalf("matching pin Invoke = %v (code %v), want Unimplemented", err, status.Code(err))
	}

	// Pipeline: Node rejects mismatched SPKI pin
	// Mismatched pin fails TLS handshake before any RPC.
	if err := dialWithPin(pinB); err == nil || status.Code(err) != codes.Unavailable {
		t.Fatalf("mismatched pin Invoke = %v (code %v), want Unavailable", err, status.Code(err))
	}

	// Empty pin is rejected by ClientCredentials.
	if _, err := ClientCredentials(""); !errors.Is(err, ErrInvalidPin) {
		t.Fatalf("ClientCredentials(\"\") = %v, want ErrInvalidPin", err)
	}
	if _, err := ClientCredentials("sha256:not-valid-pin"); !errors.Is(err, ErrInvalidPin) {
		t.Fatalf("ClientCredentials(bad) = %v, want ErrInvalidPin", err)
	}
	// Hex-encoded 32-byte pin is accepted by decodePin.
	if b, err := decodePin("sha256:000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"); err != nil || len(b) != 32 {
		t.Fatalf("decodePin(hex) = (%d, %v), want (32, nil)", len(b), err)
	}
}
