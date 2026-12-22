package connectors

// The paths of the hub: Duq's Client ID Metadata Document and the redirect address of a sign-in.
const (
	ClientPath   = "/oauth/client.json"
	CallbackPath = "/oauth/callback"
)

// ClientDocument returns the client Duq is known as to an authorization server, of the hub at hubURL: its Client ID
// Metadata Document, served at its client_id, and the metadata of its dynamic registration. It is a public client that
// signs in by the authorization code and keeps its sign-in by a refresh token.
func ClientDocument(hubURL string) ClientMetadata {
	return ClientMetadata{
		ClientID:                hubURL + ClientPath,
		ClientName:              "Duq",
		RedirectURIs:            []string{hubURL + CallbackPath},
		GrantTypes:              []string{"authorization_code", "refresh_token"},
		ResponseTypes:           []string{"code"},
		TokenEndpointAuthMethod: "none",
	}
}
