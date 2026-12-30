package agent

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/identity"
)

// TriggerInput describes a fired time or connector-event trigger to execute in its target session.
type TriggerInput struct {
	ID      string
	Name    string
	Channel string
	Address string
	Prompt  string
	Payload string
}

// Trigger appends a fired time or connector-event trigger as an input of kind trigger in the target chat's session
// (defaulting to the owner in the default channel when Channel/Address are empty) and deduplicated by origin (A-7).
func (a *Agent) Trigger(ctx context.Context, origin string, in TriggerInput) error {
	if a.started == nil {
		return errNotStarted
	}
	if !strings.HasPrefix(origin, triggerOrigin) {
		origin = triggerOrigin + origin
	}
	place := a.started.place
	ch := strings.TrimSpace(in.Channel)
	addr := strings.TrimSpace(in.Address)
	if addr == "" || (cmp.Or(ch, place.channel) == place.channel && addr == place.address) {
		data := place.input(kindTrigger, in.Prompt)
		data.Session = triggerSession(in.ID, origin)
		data.TriggerID = in.ID
		data.TriggerName = in.Name
		data.Payload = in.Payload
		return a.ledger.put(ctx, origin, data)
	}
	ch = cmp.Or(ch, place.channel)
	policy, found, err := resolveGroupPolicy(ctx, a.parts.Allowlist, ch, addr, "")
	if err != nil {
		return err
	}
	if found && policy.Status == identity.ChatStatusBlocked {
		return nil
	}
	session := triggerTargetSession(ch, addr, place.address, in.ID, origin, policy, found)
	parentAddr := policy.ParentAddress
	if parentAddr == "" && found && policy.Address != addr {
		parentAddr = policy.Address
	}
	return a.ledger.put(ctx, origin, inputData{
		Kind:          kindTrigger,
		Session:       session,
		Channel:       ch,
		Address:       addr,
		ParentAddress: parentAddr,
		User:          place.owner,
		TriggerID:     in.ID,
		TriggerName:   in.Name,
		Payload:       in.Payload,
		ChatTitle:     policy.Title,
		GroupPrompt:   policy.Prompt,
		Message:       dialog.TextMessage(dialog.User, in.Prompt),
	})
}

func triggerSession(id, origin string) string {
	if id = strings.TrimSpace(id); id != "" {
		return "trigger:" + id
	}
	rest := strings.TrimPrefix(strings.TrimSpace(origin), triggerOrigin)
	if key, _, ok := strings.Cut(rest, ":"); ok && key != "" {
		return "trigger:" + key
	}
	return "trigger:" + cmp.Or(rest, "run")
}

func triggerTargetSession(ch, addr, ownerAddr, triggerID, origin string, policy identity.ChatPolicy, found bool) string {
	switch {
	case found && policy.Kind == identity.ChatKindDM && policy.ParentAddress == ownerAddr:
		return triggerSession(triggerID, origin)
	case found && policy.Kind == identity.ChatKindDM:
		return dmSession(ch, cmp.Or(policy.SenderID, addr))
	default:
		return groupSession(ch, addr)
	}
}

// ResolveTriggerTarget resolves a trigger target (channel, address) against the active turn place and allowlist.
// When both are empty, an active owner private topic is inherited; otherwise ("", "") selects "main".
func (a *Agent) ResolveTriggerTarget(ctx context.Context, rawChannel, rawAddress string) (string, string, error) {
	if a.started == nil {
		return "", "", errNotStarted
	}
	place := a.started.place
	turnCh, turnAddr, turnParent := turnPlaceFromContext(ctx)
	addr := strings.TrimSpace(rawAddress)
	ch := strings.TrimSpace(rawChannel)
	if addr == "" {
		return resolveEmptyTriggerTarget(place.channel, ch, turnCh, turnAddr, turnParent)
	}
	if strings.EqualFold(addr, mainSession) {
		return "", "", nil
	}
	ch = resolveTriggerChannel(place.channel, ch, turnCh)
	if ch == place.channel && addr == place.address {
		return "", "", nil
	}
	if a.parts.Allowlist == nil {
		return "", "", fmt.Errorf("chat %q is not allowlisted", addr)
	}
	resolved, err := resolveAllowedTarget(ctx, a.parts.Allowlist, ch, addr)
	if err != nil {
		return "", "", err
	}
	return ch, resolved, nil
}

func resolveEmptyTriggerTarget(defaultCh, ch, turnCh, turnAddr, turnParent string) (string, string, error) {
	if ch != "" && ch != defaultCh && ch != turnCh {
		return "", "", errors.New("address is required when channel is set")
	}
	if turnParent != "" && turnCh != "" && turnAddr != "" {
		return turnCh, turnAddr, nil
	}
	return "", "", nil
}

func resolveTriggerChannel(defaultCh, ch, turnCh string) string {
	if ch != "" {
		return ch
	}
	if turnCh != "" && turnCh != "node" {
		return turnCh
	}
	return defaultCh
}
