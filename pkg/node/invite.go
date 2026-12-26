package node

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"
)

const (
	// AndroidRevisionPrefix marks node revisions managed by Android APK releases rather than desktop binaries.
	AndroidRevisionPrefix = "android-"
	maxClaimBytes         = 16 << 10
)

var inviteURLPattern = regexp.MustCompile(`https?://[^\s"'<>]+/node-install/([A-Za-z0-9_-]+)`)

// InviteTarget holds the parsed core origin URL and one-time invite token.
type InviteTarget struct {
	Origin string
	Token  string
}

// ClaimedNode holds the credentials and metadata returned by claiming a one-time node invite.
type ClaimedNode struct {
	ID           string
	Name         string
	Title        string
	CoreAddr     string
	Key          string
	TLSPin       string
	ClientOrigin string
}

// ParseInvite extracts a core origin URL and invite token from a duq://pair deep-link, invite URL, or install snippet.
func ParseInvite(raw string) (InviteTarget, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return InviteTarget{}, errors.New("invite input is empty")
	}
	if strings.HasPrefix(trimmed, "duq://") {
		return parsePairDeepLink(trimmed)
	}
	m := inviteURLPattern.FindStringSubmatch(trimmed)
	if len(m) != 2 {
		return InviteTarget{}, errors.New("invalid node invite link")
	}
	u, err := url.Parse(m[0])
	if err != nil || u.Scheme == "" || u.Host == "" {
		return InviteTarget{}, errors.New("invalid node invite URL")
	}
	return InviteTarget{
		Origin: u.Scheme + "://" + u.Host,
		Token:  m[1],
	}, nil
}

func parsePairDeepLink(raw string) (InviteTarget, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return InviteTarget{}, fmt.Errorf("parse deep-link: %w", err)
	}
	if u.Scheme != "duq" || u.Host != "pair" {
		return InviteTarget{}, errors.New("unsupported deep-link")
	}
	q := u.Query()
	origin := strings.TrimRight(strings.TrimSpace(q.Get("origin")), "/")
	token := strings.TrimSpace(q.Get("token"))
	parsedOrigin, err := url.Parse(origin)
	if err != nil || (parsedOrigin.Scheme != "http" && parsedOrigin.Scheme != "https") || parsedOrigin.Host == "" {
		return InviteTarget{}, errors.New("invalid invite origin")
	}
	if token == "" || strings.ContainsAny(token, "/?#") {
		return InviteTarget{}, errors.New("invalid invite token")
	}
	return InviteTarget{
		Origin: parsedOrigin.Scheme + "://" + parsedOrigin.Host,
		Token:  token,
	}, nil
}

// Claim redeems a single-use node invite using the caller-provided POST function without importing net/http (A-3).
func Claim(
	ctx context.Context,
	post func(ctx context.Context, claimURL string) (statusCode int, body io.ReadCloser, err error),
	origin, token string,
) (ClaimedNode, error) {
	if post == nil {
		return ClaimedNode{}, errors.New("http post function is required")
	}
	cleanOrigin := strings.TrimRight(strings.TrimSpace(origin), "/")
	cleanToken := strings.TrimSpace(token)
	if cleanOrigin == "" || cleanToken == "" {
		return ClaimedNode{}, errors.New("origin and token are required")
	}
	claimURL := cleanOrigin + "/node-install/" + url.PathEscape(cleanToken) + "/claim"
	statusCode, body, err := post(ctx, claimURL)
	if err != nil {
		return ClaimedNode{}, err
	}
	if body == nil {
		return ClaimedNode{}, errors.New("empty claim response body")
	}
	defer func() { _ = body.Close() }() //nolint:errcheck // response body already read before close.
	rawBody, err := io.ReadAll(io.LimitReader(body, maxClaimBytes))
	if err != nil {
		return ClaimedNode{}, err
	}
	if statusCode != 200 {
		return ClaimedNode{}, fmt.Errorf("claim failed: status %d", statusCode)
	}
	return parseClaimPayload(string(rawBody))
}

func parseClaimPayload(raw string) (ClaimedNode, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(strings.TrimRight(normalized, "\n"), "\n")
	if len(lines) < 4 {
		return ClaimedNode{}, errors.New("incomplete claim payload")
	}
	name, err := ParseName(strings.TrimSpace(lines[0]))
	if err != nil {
		return ClaimedNode{}, err
	}
	coreAddr := strings.TrimSpace(lines[1])
	if coreAddr == "" {
		return ClaimedNode{}, errors.New("missing core address in claim payload")
	}
	key, err := ParseKey(strings.TrimSpace(lines[2]))
	if err != nil {
		return ClaimedNode{}, err
	}
	pin := strings.TrimSpace(lines[3])
	if pin == "" {
		return ClaimedNode{}, errors.New("missing TLS pin in claim payload")
	}
	return ClaimedNode{
		Name:         name.String(),
		CoreAddr:     coreAddr,
		Key:          key.Text(),
		TLSPin:       pin,
		Title:        lineAt(lines, 4),
		ClientOrigin: lineAt(lines, 5),
		ID:           lineAt(lines, 6),
	}, nil
}

func lineAt(lines []string, idx int) string {
	if idx < len(lines) {
		return strings.TrimSpace(lines[idx])
	}
	return ""
}
