package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/toolschema"
)

const (
	manageChatsTool        = "manage_chats"
	manageChatsDescription = "Inspect and configure allowlist policies for group chats, forum topics, and non-owner DMs: list chats (including discovered forum topics with their human titles), allow or block a chat, configure group require_mention and custom prompt instructions by address or unique title match, or delete a chat policy."
	maxRoomBuffer          = 20
	topicAddressSeparator  = "/topic/"
)

// baseGroupAddress strips any forum topic suffix ("<chat_id>/topic/<thread_id>") to yield the base group address.
func baseGroupAddress(address string) string {
	base, _, _ := strings.Cut(address, topicAddressSeparator)
	return base
}

type roomKey struct {
	channel string
	address string
}

type roomBuffers struct {
	mu    sync.Mutex
	rooms map[roomKey][]roomLine
}

func (b *roomBuffers) add(ch, address string, line roomLine) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.rooms == nil {
		b.rooms = make(map[roomKey][]roomLine)
	}
	key := roomKey{channel: ch, address: address}
	buf := b.rooms[key]
	buf = append(buf, line)
	if len(buf) > maxRoomBuffer {
		buf = slices.Clone(buf[len(buf)-maxRoomBuffer:])
	}
	b.rooms[key] = buf
}

func (b *roomBuffers) drain(ch, address string) []roomLine {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.rooms) == 0 {
		return nil
	}
	key := roomKey{channel: ch, address: address}
	buf := b.rooms[key]
	delete(b.rooms, key)
	return buf
}

func (b *roomBuffers) clearChat(ch, baseAddr string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for key := range b.rooms {
		if key.channel != ch {
			continue
		}
		if key.address == baseAddr || strings.HasPrefix(key.address, baseAddr+topicAddressSeparator) {
			delete(b.rooms, key)
		}
	}
}

type manageChatsArgs struct {
	Action         string  `json:"action" jsonschema:"Action to perform: list, allow, block, configure, or delete"`
	Channel        string  `json:"channel,omitempty" jsonschema:"Channel name (e.g. telegram); optional filter for list, required for other actions"`
	Address        string  `json:"address,omitempty" jsonschema:"Chat address (e.g. -1001, -1001/topic/9, or DM chat_id) or unique human title match for existing/discovered chats"`
	Kind           string  `json:"kind,omitempty" jsonschema:"Optional chat kind (group or dm); inferred from address when omitted"`
	RequireMention *bool   `json:"require_mention,omitempty" jsonschema:"For configure or allow: require @mention, command, or reply to bot in groups"`
	Prompt         *string `json:"prompt,omitempty" jsonschema:"For configure or allow: custom owner instruction injected into this group's turns"`
	Title          *string `json:"title,omitempty" jsonschema:"Optional human-readable chat title"`
}

type chatSummary struct {
	Channel        string              `json:"channel"`
	Address        string              `json:"address"`
	Kind           identity.ChatKind   `json:"kind"`
	Status         identity.ChatStatus `json:"status"`
	Title          string              `json:"title,omitempty"`
	RequireMention bool                `json:"require_mention"`
	Prompt         string              `json:"prompt,omitempty"`
}

// NewManageChats returns the owner-only manage_chats tool (Consequences: false) over allowlist.
func NewManageChats(allowlist identity.Allowlist) (tools.Tool, error) {
	if allowlist == nil {
		return tools.Tool{}, errors.New("agent: no allowlist")
	}
	schema, err := toolschema.For[manageChatsArgs]()
	if err != nil {
		return tools.Tool{}, err
	}
	mc := manageChats{allowlist: allowlist, schema: schema}
	return tools.Tool{
		Name:        manageChatsTool,
		Description: manageChatsDescription,
		InputSchema: schema,
		Bounded:     true,
		Call:        mc.call,
	}, nil
}

type manageChats struct {
	allowlist identity.Allowlist
	schema    json.RawMessage
}

func chatToolErr(msg string) tools.Result {
	return tools.Result{Content: manageChatsTool + ": " + msg, IsError: true}
}

func (m manageChats) call(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
	reason, err := toolschema.Check(m.schema, raw)
	if err != nil {
		return tools.Result{}, err
	}
	if reason != "" {
		return chatToolErr(reason), nil
	}
	var args manageChatsArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return chatToolErr(err.Error()), nil
	}
	switch args.Action {
	case "list":
		return m.list(ctx, args.Channel)
	case "allow":
		return m.setStatus(ctx, args, identity.ChatStatusAllowed)
	case "block":
		return m.setStatus(ctx, args, identity.ChatStatusBlocked)
	case "configure":
		return m.configure(ctx, args)
	case "delete":
		return m.remove(ctx, args)
	default:
		return chatToolErr(fmt.Sprintf("unsupported action %q", args.Action)), nil
	}
}

func (m manageChats) list(ctx context.Context, ch string) (tools.Result, error) {
	policies, err := m.allowlist.ListChats(ctx, strings.TrimSpace(ch))
	if err != nil {
		return tools.Result{}, err
	}
	items := make([]chatSummary, 0, len(policies))
	for _, p := range policies {
		items = append(items, summarizeChatPolicy(p))
	}
	return encodeChatResult(struct {
		Chats []chatSummary `json:"chats"`
	}{Chats: items})
}

func (m manageChats) resolveExistingChat(ctx context.Context, ch, addr string, byTitle bool) (identity.ChatPolicy, bool, string, error) {
	policy, found, err := m.allowlist.ResolveChat(ctx, ch, addr)
	if err != nil || found || !byTitle {
		return policy, found, "", err
	}
	return resolveChatByTitle(ctx, m.allowlist, ch, addr)
}

func (m manageChats) setStatus(ctx context.Context, args manageChatsArgs, status identity.ChatStatus) (tools.Result, error) {
	ch, addr, errMsg := requireChannelAddress(args)
	if errMsg != "" {
		return chatToolErr(errMsg), nil
	}
	byTitle := status == identity.ChatStatusBlocked || !looksLikeChatAddress(addr)
	policy, found, titleErr, err := m.resolveExistingChat(ctx, ch, addr, byTitle)
	if err != nil {
		return tools.Result{}, err
	}
	if titleErr != "" {
		return chatToolErr(titleErr), nil
	}
	if !found {
		policy = identity.ChatPolicy{Channel: ch, Address: addr, RequireMention: true}
	}
	if kindErr := applyStatusPolicyKind(&policy, args.Kind, !found); kindErr != "" {
		return chatToolErr(kindErr), nil
	}
	policy.Status = status
	policy.PendingText = ""
	applyChatFields(&policy, args)
	if err := m.allowlist.PutChat(ctx, policy); err != nil {
		return tools.Result{}, err
	}
	return encodeChatResult(summarizeChatPolicy(policy))
}

func applyStatusPolicyKind(policy *identity.ChatPolicy, rawKind string, isNew bool) string {
	if !isNew && rawKind == "" {
		return ""
	}
	kind, kindErr := resolveManageChatKind(rawKind, policy.Address)
	if kindErr != "" {
		return kindErr
	}
	policy.Kind = kind
	if isNew {
		policy.RequireMention = kind == identity.ChatKindGroup
	}
	return ""
}

func (m manageChats) configure(ctx context.Context, args manageChatsArgs) (tools.Result, error) {
	ch, addr, errMsg := requireChannelAddress(args)
	if errMsg != "" {
		return chatToolErr(errMsg), nil
	}
	policy, found, titleErr, err := m.resolveExistingChat(ctx, ch, addr, true)
	if err != nil {
		return tools.Result{}, err
	}
	if titleErr != "" {
		return chatToolErr(titleErr), nil
	}
	if !found {
		var ok bool
		policy, ok, err = m.inheritBaseGroupPolicy(ctx, ch, addr)
		if err != nil {
			return tools.Result{}, err
		}
		if !ok {
			return chatToolErr("chat not found; allow it first"), nil
		}
	}
	applyChatFields(&policy, args)
	if err := m.allowlist.PutChat(ctx, policy); err != nil {
		return tools.Result{}, err
	}
	return encodeChatResult(summarizeChatPolicy(policy))
}

func (m manageChats) inheritBaseGroupPolicy(ctx context.Context, ch, addr string) (identity.ChatPolicy, bool, error) {
	base := baseGroupAddress(addr)
	if base == addr {
		return identity.ChatPolicy{}, false, nil
	}
	basePolicy, baseFound, err := m.allowlist.ResolveChat(ctx, ch, base)
	if err != nil || !baseFound {
		return identity.ChatPolicy{}, false, err
	}
	basePolicy.Address = addr
	basePolicy.PendingText = ""
	return basePolicy, true, nil
}

func (m manageChats) remove(ctx context.Context, args manageChatsArgs) (tools.Result, error) {
	ch, addr, errMsg := requireChannelAddress(args)
	if errMsg != "" {
		return chatToolErr(errMsg), nil
	}
	policy, found, titleErr, err := m.resolveExistingChat(ctx, ch, addr, true)
	if err != nil {
		return tools.Result{}, err
	}
	if titleErr != "" {
		return chatToolErr(titleErr), nil
	}
	if found {
		addr = policy.Address
	}
	if err := deleteChatCascade(ctx, m.allowlist, ch, addr); err != nil {
		return tools.Result{}, err
	}
	return encodeChatResult(struct {
		Deleted bool   `json:"deleted"`
		Channel string `json:"channel"`
		Address string `json:"address"`
	}{Deleted: true, Channel: ch, Address: addr})
}

func looksLikeChatAddress(addr string) bool {
	base, topic, hasTopic := strings.Cut(addr, topicAddressSeparator)
	if _, err := strconv.ParseInt(base, 10, 64); err != nil {
		return false
	}
	if !hasTopic {
		return true
	}
	_, err := strconv.ParseInt(topic, 10, 64)
	return err == nil
}

func resolveChatByTitle(ctx context.Context, allowlist identity.Allowlist, ch, rawAddr string) (identity.ChatPolicy, bool, string, error) {
	q := strings.ToLower(strings.TrimSpace(rawAddr))
	if q == "" {
		return identity.ChatPolicy{}, false, "", nil
	}
	policies, err := allowlist.ListChats(ctx, ch)
	if err != nil {
		return identity.ChatPolicy{}, false, "", err
	}
	var exact, partial []identity.ChatPolicy
	for _, p := range policies {
		switch {
		case matchesChatTitleExact(p.Title, q):
			exact = append(exact, p)
		case strings.Contains(strings.ToLower(p.Title), q):
			partial = append(partial, p)
		}
	}
	matches := exact
	if len(matches) == 0 {
		matches = partial
	}
	switch len(matches) {
	case 0:
		return identity.ChatPolicy{}, false, "", nil
	case 1:
		return matches[0], true, "", nil
	default:
		return identity.ChatPolicy{}, false, ambiguousTitleError(rawAddr, matches), nil
	}
}

func matchesChatTitleExact(title, lowerQuery string) bool {
	t := strings.ToLower(strings.TrimSpace(title))
	if t == "" {
		return false
	}
	if t == lowerQuery {
		return true
	}
	if idx := strings.LastIndex(t, " / "); idx >= 0 {
		return strings.TrimSpace(t[idx+3:]) == lowerQuery
	}
	return false
}

func ambiguousTitleError(rawAddr string, matches []identity.ChatPolicy) string {
	var b strings.Builder
	fmt.Fprintf(&b, "ambiguous title %q matches multiple chats: ", rawAddr)
	for i, p := range matches {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s (%q)", p.Address, p.Title)
	}
	return b.String()
}

func isBaseGroupBlocked(ctx context.Context, allowlist identity.Allowlist, ch, addr string) (bool, error) {
	base := baseGroupAddress(addr)
	if base == addr {
		return false, nil
	}
	bp, found, err := allowlist.ResolveChat(ctx, ch, base)
	if err != nil {
		return false, err
	}
	return found && bp.Status == identity.ChatStatusBlocked, nil
}

func resolveTargetPolicy(ctx context.Context, allowlist identity.Allowlist, ch, rawAddr string) (identity.ChatPolicy, bool, error) {
	policy, found, err := allowlist.ResolveChat(ctx, ch, rawAddr)
	if err != nil || found {
		return policy, found, err
	}
	if base := baseGroupAddress(rawAddr); base != rawAddr {
		basePolicy, baseFound, baseErr := allowlist.ResolveChat(ctx, ch, base)
		if baseErr != nil {
			return identity.ChatPolicy{}, false, baseErr
		}
		if baseFound {
			basePolicy.Address = rawAddr
			return basePolicy, true, nil
		}
	}
	policy, found, titleErr, err := resolveChatByTitle(ctx, allowlist, ch, rawAddr)
	if err != nil {
		return identity.ChatPolicy{}, false, err
	}
	if titleErr != "" {
		return identity.ChatPolicy{}, false, errors.New(titleErr)
	}
	return policy, found, nil
}

func resolveAllowedTarget(ctx context.Context, allowlist identity.Allowlist, ch, rawAddr string) (string, error) {
	policy, found, err := resolveTargetPolicy(ctx, allowlist, ch, rawAddr)
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("chat %q is not allowlisted", rawAddr)
	}
	blocked, err := isBaseGroupBlocked(ctx, allowlist, ch, policy.Address)
	if err != nil {
		return "", err
	}
	if blocked || policy.Status != identity.ChatStatusAllowed {
		return "", fmt.Errorf("chat %q is not allowed", rawAddr)
	}
	return policy.Address, nil
}

func deleteChatCascade(ctx context.Context, allowlist identity.Allowlist, ch, addr string) error {
	if allowlist == nil {
		return nil
	}
	if err := allowlist.DeleteChat(ctx, ch, addr); err != nil {
		return err
	}
	if addr != baseGroupAddress(addr) {
		return nil
	}
	chats, err := allowlist.ListChats(ctx, ch)
	if err != nil {
		return err
	}
	prefix := addr + topicAddressSeparator
	for _, p := range chats {
		if strings.HasPrefix(p.Address, prefix) {
			if err := allowlist.DeleteChat(ctx, ch, p.Address); err != nil {
				return err
			}
		}
	}
	return nil
}

func requireChannelAddress(args manageChatsArgs) (ch, addr, errMsg string) {
	ch = strings.TrimSpace(args.Channel)
	addr = strings.TrimSpace(args.Address)
	if ch == "" || addr == "" {
		return "", "", "channel and address are required"
	}
	return ch, addr, ""
}

func resolveManageChatKind(rawKind, addr string) (identity.ChatKind, string) {
	switch strings.TrimSpace(rawKind) {
	case "":
		if strings.HasPrefix(addr, "-") || strings.Contains(addr, topicAddressSeparator) {
			return identity.ChatKindGroup, ""
		}
		return identity.ChatKindDM, ""
	case string(identity.ChatKindGroup):
		return identity.ChatKindGroup, ""
	case string(identity.ChatKindDM):
		return identity.ChatKindDM, ""
	default:
		return "", fmt.Sprintf("invalid kind %q", rawKind)
	}
}

func applyChatFields(policy *identity.ChatPolicy, args manageChatsArgs) {
	if args.RequireMention != nil {
		policy.RequireMention = *args.RequireMention
	}
	if args.Prompt != nil {
		policy.Prompt = *args.Prompt
	}
	if args.Title != nil {
		policy.Title = *args.Title
	}
}

func summarizeChatPolicy(p identity.ChatPolicy) chatSummary {
	return chatSummary{
		Channel:        p.Channel,
		Address:        p.Address,
		Kind:           p.Kind,
		Status:         p.Status,
		Title:          p.Title,
		RequireMention: p.RequireMention,
		Prompt:         p.Prompt,
	}
}

func encodeChatResult(v any) (tools.Result, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return tools.Result{}, err
	}
	return tools.Result{Content: string(raw)}, nil
}
