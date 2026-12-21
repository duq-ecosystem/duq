package connectors

// The paths of Duq's public address: its Client ID Metadata Document and the redirect address of a sign-in.
const (
	ClientPath   = "/oauth/client.json"
	CallbackPath = "/oauth/callback"
)

// ClientDocument returns the client Duq is known as to an authorization server at the public address publicURL: its
// Client ID Metadata Document, served at its client_id, and the metadata of its dynamic registration. It is a public
// client that signs in by the authorization code and keeps its sign-in by a refresh token.
func ClientDocument(publicURL string) ClientMetadata {
	return ClientMetadata{
		ClientID:                publicURL + ClientPath,
		ClientName:              "Duq",
		RedirectURIs:            []string{publicURL + CallbackPath},
		GrantTypes:              []string{"authorization_code", "refresh_token"},
		ResponseTypes:           []string{"code"},
		TokenEndpointAuthMethod: "none",
	}
}
