package remote

import (
	"context"

	"google.golang.org/grpc"

	"github.com/duq-ecosystem/duq/internal/engine"
	enginev1 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v1"
)

// Credentials is the secret of the engine kept by CredentialsService at the other end of a connection.
type Credentials struct {
	service enginev1.CredentialsServiceClient
}

// NewCredentials returns the secret kept by the service on conn. Closing conn is its owner's.
func NewCredentials(conn grpc.ClientConnInterface) *Credentials {
	return &Credentials{service: enginev1.NewCredentialsServiceClient(conn)}
}

// Load returns the kept secret and whether there is one.
func (c *Credentials) Load(ctx context.Context) (string, bool, error) {
	resp, err := c.service.Load(ctx, &enginev1.LoadRequest{})
	if err != nil {
		return "", false, err
	}
	return resp.GetSecret(), resp.GetFound(), nil
}

// Save replaces the kept secret.
func (c *Credentials) Save(ctx context.Context, secret string) error {
	_, err := c.service.Save(ctx, &enginev1.SaveRequest{Secret: secret})
	return err
}

// Remove removes the kept secret.
func (c *Credentials) Remove(ctx context.Context) error {
	_, err := c.service.Remove(ctx, &enginev1.RemoveRequest{})
	return err
}

// CredentialsServer serves CredentialsService from the credentials of one engine.
type CredentialsServer struct {
	enginev1.UnimplementedCredentialsServiceServer

	credentials engine.Credentials
}

// NewCredentialsServer returns the service of credentials.
func NewCredentialsServer(credentials engine.Credentials) *CredentialsServer {
	return &CredentialsServer{credentials: credentials}
}

// Load returns the kept secret and whether there is one.
func (s *CredentialsServer) Load(ctx context.Context, _ *enginev1.LoadRequest) (*enginev1.LoadResponse, error) {
	secret, found, err := s.credentials.Load(ctx)
	if err != nil {
		return nil, err
	}
	return &enginev1.LoadResponse{Found: found, Secret: secret}, nil
}

// Save replaces the kept secret.
func (s *CredentialsServer) Save(ctx context.Context, req *enginev1.SaveRequest) (*enginev1.SaveResponse, error) {
	if err := s.credentials.Save(ctx, req.GetSecret()); err != nil {
		return nil, err
	}
	return &enginev1.SaveResponse{}, nil
}

// Remove removes the kept secret.
func (s *CredentialsServer) Remove(ctx context.Context, _ *enginev1.RemoveRequest) (*enginev1.RemoveResponse, error) {
	if err := s.credentials.Remove(ctx); err != nil {
		return nil, err
	}
	return &enginev1.RemoveResponse{}, nil
}
