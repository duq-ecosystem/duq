package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/toolschema"
)

const (
	manageChatsTool        = "manage_chats"
	manageChatsDescription = "Inspect and configure allowlist policies for group chats, forum topics, and non-owner DMs: list chats, allow or block a chat, configure group require_mention and custom prompt instructions, or delete a chat policy."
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
	Address        string  `json:"address,omitempty" jsonschema:"Chat address (e.g. -1001, -1001/topic/9, or DM chat_id)"`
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

func (m manageChats) setStatus(ctx context.Context, args manageChatsArgs, status identity.ChatStatus) (tools.Result, error) {
	ch, addr, errMsg := requireChannelAddress(args)
	if errMsg != "" {
		return chatToolErr(errMsg), nil
	}
	policy, found, err := m.allowlist.ResolveChat(ctx, ch, addr)
	if err != nil {
		return tools.Result{}, err
	}
	if !found {
		kind, kindErr := resolveManageChatKind(args.Kind, addr)
		if kindErr != "" {
			return chatToolErr(kindErr), nil
		}
		policy = identity.ChatPolicy{
			Channel:        ch,
			Address:        addr,
			Kind:           kind,
			RequireMention: kind == identity.ChatKindGroup,
		}
	} else if args.Kind != "" {
		kind, kindErr := resolveManageChatKind(args.Kind, addr)
		if kindErr != "" {
			return chatToolErr(kindErr), nil
		}
		policy.Kind = kind
	}
	policy.Status = status
	policy.PendingText = ""
	applyChatFields(&policy, args)
	if err := m.allowlist.PutChat(ctx, policy); err != nil {
		return tools.Result{}, err
	}
	return encodeChatResult(summarizeChatPolicy(policy))
}

func (m manageChats) configure(ctx context.Context, args manageChatsArgs) (tools.Result, error) {
	ch, addr, errMsg := requireChannelAddress(args)
	if errMsg != "" {
		return chatToolErr(errMsg), nil
	}
	policy, found, err := m.allowlist.ResolveChat(ctx, ch, addr)
	if err != nil {
		return tools.Result{}, err
	}
	if !found {
		base := baseGroupAddress(addr)
		if base == addr {
			return chatToolErr("chat not found; allow it first"), nil
		}
		basePolicy, baseFound, baseErr := m.allowlist.ResolveChat(ctx, ch, base)
		if baseErr != nil {
			return tools.Result{}, baseErr
		}
		if !baseFound {
			return chatToolErr("chat not found; allow it first"), nil
		}
		policy = basePolicy
		policy.Address = addr
		policy.PendingText = ""
	}
	applyChatFields(&policy, args)
	if err := m.allowlist.PutChat(ctx, policy); err != nil {
		return tools.Result{}, err
	}
	return encodeChatResult(summarizeChatPolicy(policy))
}

func (m manageChats) remove(ctx context.Context, args manageChatsArgs) (tools.Result, error) {
	ch, addr, errMsg := requireChannelAddress(args)
	if errMsg != "" {
		return chatToolErr(errMsg), nil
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
