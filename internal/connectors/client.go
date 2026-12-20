package connectors

import "github.com/duq-ecosystem/duq/internal/connectors/mcp"

// ClientDocument returns the client Duq is known as to an authorization server at the public address publicURL: its
// Client ID Metadata Document, served at its client_id, and the metadata of its dynamic registration. It is a public
// client that signs in by the authorization code and keeps its sign-in by a refresh token.
func ClientDocument(publicURL string) mcp.ClientMetadata {
	return mcp.ClientMetadata{
		ClientID:                publicURL + "/oauth/client.json",
		ClientName:              "Duq",
		RedirectURIs:            []string{publicURL + "/oauth/callback"},
		GrantTypes:              []string{"authorization_code", "refresh_token"},
		ResponseTypes:           []string{"code"},
		TokenEndpointAuthMethod: "none",
	}
}
