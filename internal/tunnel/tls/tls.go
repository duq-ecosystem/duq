// Package tls provides ECDSA P-256 certificate generation and SPKI SHA-256 pin verification for DUQ_NODES_PORT.
package tls

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"google.golang.org/grpc/credentials"

	"github.com/duq-ecosystem/duq/internal/secrets"
)

// ErrInvalidPin is returned when a SPKI pin is empty or malformed.
var ErrInvalidPin = errors.New("invalid node TLS SPKI pin")

// ErrPinMismatch is returned when the server certificate's SPKI digest does not match the pinned digest.
var ErrPinMismatch = errors.New("node TLS SPKI pin mismatch")

type storedKeypair struct {
	CertPEM string `json:"cert_pem"`
	KeyPEM  string `json:"key_pem"`
}

// EnsureCert loads the nodes TLS keypair from secrets.NodesTLS() or generates and stores a new ECDSA P-256 keypair.
// It returns the parsed tls.Certificate and its base64-encoded SHA-256 SPKI pin.
func EnsureCert(ctx context.Context, store secrets.Store) (tls.Certificate, string, error) {
	raw, err := store.Get(ctx, secrets.NodesTLS())
	if errors.Is(err, secrets.ErrNotFound) {
		var kp storedKeypair
		kp, err = generateKeypair()
		if err != nil {
			return tls.Certificate{}, "", err
		}
		var encoded []byte
		encoded, err = json.Marshal(kp)
		if err != nil {
			return tls.Certificate{}, "", err
		}
		if err = store.Put(ctx, secrets.NodesTLS(), string(encoded)); err != nil {
			return tls.Certificate{}, "", err
		}
		raw = string(encoded)
	} else if err != nil {
		return tls.Certificate{}, "", err
	}

	var kp storedKeypair
	if err := json.Unmarshal([]byte(raw), &kp); err != nil {
		return tls.Certificate{}, "", fmt.Errorf("unmarshal nodes TLS keypair: %w", err)
	}
	cert, err := tls.X509KeyPair([]byte(kp.CertPEM), []byte(kp.KeyPEM))
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("parse nodes TLS keypair: %w", err)
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("parse nodes TLS leaf certificate: %w", err)
	}
	cert.Leaf = leaf
	return cert, SPKIPin(leaf), nil
}

// SPKIPin returns the base64-encoded SHA-256 digest of cert's SubjectPublicKeyInfo.
func SPKIPin(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	return base64.StdEncoding.EncodeToString(sum[:])
}

// ServerCredentials returns gRPC TLS server credentials using cert with TLS 1.3 minimum.
func ServerCredentials(cert tls.Certificate) credentials.TransportCredentials {
	return credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS13,
	})
}

// ClientCredentials returns gRPC TLS client credentials that verify the server certificate's SPKI SHA-256 pin
// without consulting system CAs.
func ClientCredentials(pin string) (credentials.TransportCredentials, error) {
	want, err := decodePin(pin)
	if err != nil {
		return nil, err
	}
	return credentials.NewTLS(&tls.Config{ // NOSONAR: SPKI pinning in VerifyPeerCertificate replaces CA verification.
		// #nosec G402 -- SPKI pinning in VerifyPeerCertificate replaces CA verification.
		InsecureSkipVerify:     true, // NOSONAR: SPKI pinning in VerifyPeerCertificate replaces CA verification.
		SessionTicketsDisabled: true,
		MinVersion:             tls.VersionTLS13,
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return ErrPinMismatch
			}
			leaf, err := x509.ParseCertificate(rawCerts[0])
			if err != nil {
				return err
			}
			got := sha256.Sum256(leaf.RawSubjectPublicKeyInfo)
			if subtle.ConstantTimeCompare(got[:], want) != 1 {
				return ErrPinMismatch
			}
			return nil
		},
	}), nil
}

func decodePin(pin string) ([]byte, error) {
	p := strings.TrimPrefix(strings.TrimSpace(pin), "sha256:")
	if p == "" {
		return nil, ErrInvalidPin
	}
	if b, err := base64.StdEncoding.DecodeString(p); err == nil && len(b) == sha256.Size {
		return b, nil
	}
	if b, err := hex.DecodeString(p); err == nil && len(b) == sha256.Size {
		return b, nil
	}
	return nil, ErrInvalidPin
}

func generateKeypair() (storedKeypair, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return storedKeypair{}, fmt.Errorf("generate ECDSA P-256 key: %w", err)
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return storedKeypair{}, fmt.Errorf("generate serial: %w", err)
	}
	now := time.Now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "duq-nodes"},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(10 * 365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return storedKeypair{}, fmt.Errorf("create certificate: %w", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return storedKeypair{}, fmt.Errorf("marshal EC key: %w", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return storedKeypair{CertPEM: string(certPEM), KeyPEM: string(keyPEM)}, nil
}
