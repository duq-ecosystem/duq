package agent

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/said"
	"github.com/duq-ecosystem/duq/internal/speech"
)

// stranger is the reply to a message of anybody but the owner.
const stranger = "This is a private assistant. It does not talk to strangers."

// onlyText is the reply to a message of the owner that has no text.
const onlyText = "Only text messages are supported."

// minAutoEnrollVoiceprintMs is the minimum speech duration (1.5s) required to auto-enroll the owner's voiceprint.
const minAutoEnrollVoiceprintMs uint32 = 1500

// intake takes what arrives from the channels: it keeps the inputs of the owner, the commands of the core among
// them, in the journal, enforces zero-token allowlist policies on groups and non-owner DMs, and answers legacy strangers.
type intake struct {
	log         *slog.Logger
	identity    identity.Identity
	allowlist   identity.Allowlist
	locations   identity.Locations
	geocoder    identity.Geocoder
	defaultChan channel.Channel
	speech      speech.Speech
	// commands are the commands of the core by name.
	commands map[string]command.Command
	place    place
	ledger   *ledger
	rooms    roomBuffers
}

// accept resolves the sender of the message of the channel. A message of the owner is appended to the journal with
// the owner as its user and the name of its command, a command of the core as an input of its own kind, but a
// message without text, which is answered by the fixed reply and not kept; anybody else is gated by Allowlist (or
// answered with stranger when Allowlist is nil), and nothing unauthorized is kept. A press on an approval card of the
// owner is appended to the journal addressed to where the card was pressed; a press of the owner on a choice runs
// DM allow/block decisions or a core command; any non-owner approval/command press is ignored.
func (in *intake) accept(ctx context.Context, ch channel.Channel, m channel.Inbound) error {
	if ch.Name() == "node" {
		return in.acceptNode(ctx, ch, m)
	}
	if m.Membership != nil {
		return in.acceptMembership(ctx, ch, m)
	}
	user, known, err := in.identity.Resolve(ctx, ch.Name(), m.Sender)
	if err != nil {
		return err
	}
	byOwner := known && user.Owner
	if err := in.noteOwnerLanguage(ctx, user, byOwner, m.Language); err != nil {
		return err
	}
	if done, err := in.applyInboundLocation(ctx, user, byOwner, &m); err != nil || done {
		return err
	}
	if m.ChatKind == "group" {
		return in.acceptGroup(ctx, ch, m, user, byOwner)
	}
	if m.Press != nil {
		return in.acceptPress(ctx, ch, m, user, byOwner)
	}
	if !byOwner {
		return in.acceptStrangerDM(ctx, ch, m)
	}
	return in.acceptOwner(ctx, ch, m, user)
}

func (in *intake) acceptMembership(ctx context.Context, ch channel.Channel, m channel.Inbound) error {
	addr := cmp.Or(m.ParentAddress, m.Address)
	if !m.Membership.Joined {
		in.rooms.clearChat(ch.Name(), addr)
		return deleteChatCascade(ctx, in.allowlist, ch.Name(), addr)
	}
	adderID := cmp.Or(m.Membership.AddedBy, m.Sender)
	adder, known, err := in.identity.Resolve(ctx, ch.Name(), adderID)
	if err != nil {
		return err
	}
	if known && adder.Owner && in.allowlist != nil {
		return in.allowlistOwnerGroup(ctx, ch.Name(), addr, cmp.Or(m.Membership.Title, m.ChatTitle), adderID, m.Membership.IsAdmin)
	}
	if in.allowlist != nil {
		existing, found, err := in.allowlist.ResolveChat(ctx, ch.Name(), addr)
		if err != nil {
			return err
		}
		if found && existing.Status == identity.ChatStatusAllowed {
			if m.Membership.IsAdmin && existing.Prompt == "" {
				return in.syncGroupAdminRequireMention(ctx, ch.Name(), existing, true)
			}
			return nil
		}
	}
	in.leaveChat(ctx, ch, m.Address)
	return nil
}

func (in *intake) allowlistOwnerGroup(ctx context.Context, channelName, addr, title, adderID string, isAdmin bool) error {
	existing, found, err := in.allowlist.ResolveChat(ctx, channelName, addr)
	if err != nil {
		return err
	}
	if found && existing.Status == identity.ChatStatusAllowed {
		if title != "" {
			existing.Title = title
		}
		existing.Kind = identity.ChatKindGroup
		existing.SenderID = adderID
		if existing.Prompt != "" {
			return in.allowlist.PutChat(ctx, existing)
		}
		return in.syncGroupAdminRequireMention(ctx, channelName, existing, isAdmin)
	}
	return in.allowlist.PutChat(ctx, identity.ChatPolicy{
		Channel:        channelName,
		Address:        addr,
		Kind:           identity.ChatKindGroup,
		Status:         identity.ChatStatusAllowed,
		Title:          title,
		SenderID:       adderID,
		RequireMention: !isAdmin,
	})
}

func (in *intake) syncGroupAdminRequireMention(ctx context.Context, channelName string, base identity.ChatPolicy, isAdmin bool) error {
	wantRequire := !isAdmin
	base.RequireMention = wantRequire
	if err := in.allowlist.PutChat(ctx, base); err != nil {
		return err
	}
	chats, err := in.allowlist.ListChats(ctx, channelName)
	if err != nil {
		return err
	}
	for _, p := range chats {
		if p.ParentAddress == base.Address && p.Status == identity.ChatStatusAllowed && p.Prompt == "" && p.RequireMention != wantRequire {
			p.RequireMention = wantRequire
			if err := in.allowlist.PutChat(ctx, p); err != nil {
				return err
			}
		}
	}
	return nil
}

func (in *intake) leaveChat(ctx context.Context, ch channel.Channel, address string) {
	leaver, ok := ch.(channel.GroupLeaver)
	if !ok {
		return
	}
	if err := leaver.LeaveChat(ctx, address); err != nil && ctx.Err() == nil {
		in.log.Warn("leave unauthorized group failed", "channel", ch.Name(), "address", address, "error", err)
	}
}

func (in *intake) resolveGroupPolicy(ctx context.Context, channelName, address, parentAddress string) (identity.ChatPolicy, bool, error) {
	return resolveGroupPolicy(ctx, in.allowlist, channelName, address, parentAddress)
}

func resolveGroupPolicy(ctx context.Context, allowlist identity.Allowlist, channelName, address, parentAddress string) (identity.ChatPolicy, bool, error) {
	if allowlist == nil {
		return identity.ChatPolicy{}, false, nil
	}
	policy, found, err := allowlist.ResolveChat(ctx, channelName, address)
	if err != nil {
		return identity.ChatPolicy{}, false, err
	}
	parent := cmp.Or(parentAddress, policy.ParentAddress)
	if parent == "" || parent == address {
		if !found {
			return findParentGroupPolicy(ctx, allowlist, channelName, address)
		}
		return policy, true, nil
	}
	return mergeParentGroupPolicy(ctx, allowlist, channelName, parent, policy, found)
}

func mergeParentGroupPolicy(ctx context.Context, allowlist identity.Allowlist, channelName, parent string, policy identity.ChatPolicy, found bool) (identity.ChatPolicy, bool, error) {
	basePolicy, baseFound, err := allowlist.ResolveChat(ctx, channelName, parent)
	if err != nil {
		return identity.ChatPolicy{}, false, err
	}
	if baseFound && basePolicy.Status == identity.ChatStatusBlocked {
		return basePolicy, true, nil
	}
	if !found {
		return basePolicy, baseFound, nil
	}
	if baseFound {
		policy.Prompt = cmp.Or(policy.Prompt, basePolicy.Prompt)
		policy.Title = cmp.Or(policy.Title, basePolicy.Title)
	}
	policy.ParentAddress = cmp.Or(policy.ParentAddress, parent)
	return policy, true, nil
}

func (in *intake) admitGroup(ctx context.Context, ch channel.Channel, m channel.Inbound, byOwner bool) (identity.ChatPolicy, bool, error) {
	if in.allowlist == nil {
		in.leaveChat(ctx, ch, m.Address)
		return identity.ChatPolicy{}, false, nil
	}
	policy, found, err := in.resolveGroupPolicy(ctx, ch.Name(), m.Address, m.ParentAddress)
	if err != nil {
		return identity.ChatPolicy{}, false, err
	}
	if !found {
		if !byOwner {
			in.leaveChat(ctx, ch, m.Address)
			return identity.ChatPolicy{}, false, nil
		}
		baseAddr := cmp.Or(m.ParentAddress, m.Address)
		policy = identity.ChatPolicy{
			Channel:        ch.Name(),
			Address:        baseAddr,
			Kind:           identity.ChatKindGroup,
			Status:         identity.ChatStatusAllowed,
			Title:          parentChatTitle(m.Address, baseAddr, m.ChatTitle),
			SenderID:       m.Sender,
			RequireMention: !m.BotAdmin,
		}
		if err := in.allowlist.PutChat(ctx, policy); err != nil {
			return identity.ChatPolicy{}, false, err
		}
	}
	if policy.Status != identity.ChatStatusAllowed {
		if policy.Status == identity.ChatStatusBlocked {
			in.leaveChat(ctx, ch, m.Address)
		}
		return identity.ChatPolicy{}, false, nil
	}
	if err := in.syncAllowedGroupRoom(ctx, ch.Name(), m, &policy); err != nil {
		return identity.ChatPolicy{}, false, err
	}
	return policy, true, nil
}

func parentChatTitle(address, base, title string) string {
	if address != base {
		if idx := strings.LastIndex(title, " / "); idx > 0 {
			return strings.TrimSpace(title[:idx])
		}
	}
	return title
}

func (in *intake) syncAllowedGroupRoom(ctx context.Context, channelName string, m channel.Inbound, policy *identity.ChatPolicy) error {
	if m.ParentAddress != "" && policy.Address != m.Address {
		return in.indexDiscoveredSubRoom(ctx, channelName, m, policy)
	}
	updateTitle := shouldSyncRoomTitle(policy.Title, m.ChatTitle, m)
	updateParent := m.ParentAddress != "" && policy.ParentAddress != m.ParentAddress
	if !updateTitle && !updateParent {
		return nil
	}
	stored, ok, err := in.allowlist.ResolveChat(ctx, channelName, m.Address)
	if err != nil || !ok {
		return err
	}
	if shouldSyncRoomTitle(stored.Title, m.ChatTitle, m) {
		stored.Title = m.ChatTitle
	}
	if m.ParentAddress != "" && stored.ParentAddress == "" {
		stored.ParentAddress = m.ParentAddress
	}
	if err := in.allowlist.PutChat(ctx, stored); err != nil {
		return err
	}
	policy.Title = cmp.Or(stored.Title, policy.Title)
	return nil
}

func (in *intake) indexDiscoveredSubRoom(ctx context.Context, channelName string, m channel.Inbound, policy *identity.ChatPolicy) error {
	sub := identity.ChatPolicy{
		Channel:        channelName,
		Address:        m.Address,
		ParentAddress:  m.ParentAddress,
		Kind:           identity.ChatKindGroup,
		Status:         identity.ChatStatusAllowed,
		Title:          cmp.Or(m.ChatTitle, policy.Title),
		SenderID:       policy.SenderID,
		RequireMention: policy.RequireMention,
	}
	if err := in.allowlist.PutChat(ctx, sub); err != nil {
		return err
	}
	policy.Address = sub.Address
	policy.ParentAddress = sub.ParentAddress
	policy.Title = sub.Title
	return nil
}

func shouldSyncRoomTitle(current, incoming string, m channel.Inbound) bool {
	if incoming == "" || incoming == current {
		return false
	}
	return current == "" || isEmptyRoomUpdate(m)
}

func isEmptyRoomUpdate(m channel.Inbound) bool {
	return m.Text == "" &&
		len(m.Attachments) == 0 &&
		m.MediaMeta == "" &&
		m.Voice == nil &&
		m.Reaction == nil &&
		m.Press == nil &&
		m.AttachmentError == ""
}

func (in *intake) acceptGroup(ctx context.Context, ch channel.Channel, m channel.Inbound, user identity.User, byOwner bool) error {
	policy, allowed, err := in.admitGroup(ctx, ch, m, byOwner)
	if err != nil || !allowed {
		return err
	}
	if m.Press != nil {
		return in.acceptGroupPress(ctx, ch, m, policy, user, byOwner)
	}
	if isEmptyRoomUpdate(m) {
		return nil
	}
	if policy.RequireMention && !m.Addressed {
		in.bufferRoomMessage(ch.Name(), m, byOwner)
		return nil
	}
	return in.acceptAddressedGroup(ctx, ch, m, policy, user, byOwner)
}

func (in *intake) acceptGroupPress(ctx context.Context, ch channel.Channel, m channel.Inbound, policy identity.ChatPolicy, user identity.User, byOwner bool) error {
	cp, ok := m.Press.(channel.ChoicePress)
	if !ok {
		return nil
	}
	label, ok := strings.CutPrefix(cp.ID, channel.SayChoicePrefix)
	if !ok || strings.TrimSpace(label) == "" {
		return nil
	}
	inData := in.groupInput(ch.Name(), m, policy, user, byOwner)
	inData.Addressed = true
	inData.Message = dialog.TextMessage(dialog.User, "[button press: "+strings.TrimSpace(label)+"]")
	inData.RoomContext = in.rooms.drain(ch.Name(), m.Address)
	return in.ledger.put(ctx, origin(ch, m.ID), inData)
}

func (in *intake) bufferRoomMessage(channelName string, m channel.Inbound, byOwner bool) {
	if m.Reaction != nil {
		return
	}
	text := m.Text
	if text == "" {
		switch {
		case len(m.Attachments) > 0:
			text = "[attachment]"
		case m.Voice != nil:
			text = "[voice message]"
		}
	}
	if text == "" && m.MediaMeta == "" {
		return
	}
	in.rooms.add(channelName, m.Address, m.ParentAddress, roomLine{
		SenderName: m.SenderName,
		SenderID:   m.Sender,
		MessageID:  m.MessageID,
		Text:       text,
		MediaMeta:  m.MediaMeta,
		ByOwner:    byOwner,
	})
}

func (in *intake) groupInput(channelName string, m channel.Inbound, policy identity.ChatPolicy, user identity.User, byOwner bool) inputData {
	turnUser := m.Sender
	if byOwner {
		turnUser = user.ID
	}
	if turnUser == "" {
		turnUser = "participant"
	}
	chatTitle := cmp.Or(m.ChatTitle, policy.Title)
	if policy.Address == m.Address && policy.Title != "" {
		chatTitle = policy.Title
	}
	return inputData{
		Kind:          kindMessage,
		Session:       groupSession(channelName, m.Address),
		Channel:       channelName,
		Address:       m.Address,
		ParentAddress: m.ParentAddress,
		User:          turnUser,
		Modality:      "text",
		MessageID:     m.MessageID,
		Reply:         toReplyData(m.Reply),
		MediaMeta:     m.MediaMeta,
		SenderID:      m.Sender,
		SenderName:    m.SenderName,
		ByOwner:       byOwner,
		Addressed:     m.Addressed,
		ChatTitle:     chatTitle,
		ChatContext:   m.ChatContext,
		GroupPrompt:   policy.Prompt,
	}
}

func (in *intake) acceptAddressedGroup(ctx context.Context, ch channel.Channel, m channel.Inbound, policy identity.ChatPolicy, user identity.User, byOwner bool) error {
	inData := in.groupInput(ch.Name(), m, policy, user, byOwner)
	switch {
	case m.Voice != nil:
		ok, err := in.fillVoiceInput(ctx, m, user, byOwner, &inData)
		if err != nil || !ok {
			return err
		}
	case m.Reaction != nil:
		inData.Reaction = toReactionData(m.Reaction)
		inData.Message = dialog.TextMessage(dialog.User, "")
	case m.AttachmentError != "" || (m.Text == "" && len(m.Attachments) == 0 && m.MediaMeta == ""):
		return nil
	default:
		text := m.Text
		if byOwner {
			var err error
			if text, err = in.redacted(ctx, text); err != nil {
				return err
			}
		}
		inData.Message = inboundMessage(text, m.Attachments)
	}
	inData.RoomContext = in.rooms.drain(ch.Name(), m.Address)
	return in.ledger.put(ctx, origin(ch, m.ID), inData)
}

func (in *intake) fillVoiceInput(ctx context.Context, m channel.Inbound, user identity.User, byOwner bool, inData *inputData) (bool, error) {
	if in.speech == nil {
		return false, nil
	}
	text, err := in.speech.Transcribe(ctx, m.Voice.Audio, m.Voice.MimeType)
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(text) == "" {
		return false, nil
	}
	if byOwner {
		in.maybeAutoEnrollVoiceprint(ctx, m.Voice.Audio, m.Voice.MimeType, user)
	}
	inData.Modality = "voice"
	inData.Message = dialog.TextMessage(dialog.User, text)
	return true, nil
}

func (in *intake) acceptStrangerDM(ctx context.Context, ch channel.Channel, m channel.Inbound) error {
	if in.allowlist == nil {
		// A stranger must not be able to start a model call.
		if err := send(ctx, ch, m.Address, stranger); err != nil {
			notSent(in.log, origin(ch, m.ID), err)
		}
		return nil
	}
	policy, found, err := in.allowlist.ResolveChat(ctx, ch.Name(), m.Address)
	if err != nil {
		return err
	}
	if !found {
		return in.requestDMAllow(ctx, ch, m)
	}
	if policy.Status != identity.ChatStatusAllowed {
		return nil
	}
	return in.acceptAllowedDM(ctx, ch, m)
}

func (in *intake) requestDMAllow(ctx context.Context, ch channel.Channel, m channel.Inbound) error {
	preview := previewInboundText(m)
	if err := in.allowlist.PutChat(ctx, identity.ChatPolicy{
		Channel:     ch.Name(),
		Address:     m.Address,
		Kind:        identity.ChatKindDM,
		Status:      identity.ChatStatusPending,
		Title:       m.SenderName,
		SenderID:    m.Sender,
		PendingText: preview,
	}); err != nil {
		return err
	}
	sender := cmp.Or(m.SenderName, m.Sender)
	cardText := channel.Plain(fmt.Sprintf("DM request from %s (id:%s) on %s:\n\n%s", sender, m.Sender, ch.Name(), preview))
	choices, ok := in.defaultChan.(channel.Choices)
	if !ok {
		if err := send(ctx, in.defaultChan, in.place.address, cardText); err != nil && ctx.Err() == nil {
			notSent(in.log, origin(ch, m.ID), err)
		}
		return nil
	}
	buttons := []channel.Choice{
		{ID: fmt.Sprintf("chatallow:%s:%s", ch.Name(), m.Address), Label: "Allow"},
		{ID: fmt.Sprintf("chatblock:%s:%s", ch.Name(), m.Address), Label: "Block"},
	}
	if err := choices.SendChoices(ctx, in.place.address, cardText, buttons); err != nil && ctx.Err() == nil {
		notSent(in.log, origin(ch, m.ID), err)
	}
	return nil
}

func previewInboundText(m channel.Inbound) string {
	switch {
	case strings.TrimSpace(m.Text) != "":
		return m.Text
	case m.MediaMeta != "":
		return m.MediaMeta
	case len(m.Attachments) > 0:
		return "[attachment]"
	case m.Voice != nil:
		return "[voice message]"
	default:
		return "[message]"
	}
}

func (in *intake) acceptAllowedDM(ctx context.Context, ch channel.Channel, m channel.Inbound) error {
	session := dmSession(ch.Name(), m.Sender)
	inData := inputData{
		Kind:       kindMessage,
		Session:    session,
		Channel:    ch.Name(),
		Address:    m.Address,
		User:       session,
		Modality:   "text",
		MessageID:  m.MessageID,
		Reply:      toReplyData(m.Reply),
		MediaMeta:  m.MediaMeta,
		SenderID:   m.Sender,
		SenderName: m.SenderName,
	}
	switch {
	case m.Voice != nil:
		ok, err := in.fillVoiceInput(ctx, m, identity.User{}, false, &inData)
		if err != nil || !ok {
			return err
		}
	case m.Reaction != nil:
		inData.Reaction = toReactionData(m.Reaction)
		inData.Message = dialog.TextMessage(dialog.User, "")
	case m.AttachmentError != "":
		if err := send(ctx, ch, m.Address, channel.Plain(m.AttachmentError)); err != nil && ctx.Err() == nil {
			notSent(in.log, origin(ch, m.ID), err)
		}
		return nil
	case m.Text == "" && len(m.Attachments) == 0 && m.MediaMeta == "":
		return nil
	default:
		inData.Message = inboundMessage(m.Text, m.Attachments)
	}
	return in.ledger.put(ctx, origin(ch, m.ID), inData)
}

func (in *intake) decideDM(ctx context.Context, ch channel.Channel, m channel.Inbound, rest string, allow bool) error {
	targetChan, targetAddr, ok := strings.Cut(rest, ":")
	if in.allowlist == nil || !ok || targetChan == "" || targetAddr == "" {
		return nil
	}
	policy, found, err := in.allowlist.ResolveChat(ctx, targetChan, targetAddr)
	if err != nil {
		return err
	}
	if !found {
		policy = identity.ChatPolicy{Channel: targetChan, Address: targetAddr, Kind: identity.ChatKindDM}
	}
	pendingText := policy.PendingText
	policy.PendingText = ""
	policy.Status = dmDecisionStatus(allow)
	if err := in.allowlist.PutChat(ctx, policy); err != nil {
		return err
	}
	in.sendDMDecisionAck(ctx, ch, m, policy.Status, targetChan, targetAddr)
	if !allow || strings.TrimSpace(pendingText) == "" {
		return nil
	}
	return in.queueAllowedDM(ctx, ch, m, policy, pendingText)
}

func dmDecisionStatus(allow bool) identity.ChatStatus {
	if allow {
		return identity.ChatStatusAllowed
	}
	return identity.ChatStatusBlocked
}

func (in *intake) sendDMDecisionAck(ctx context.Context, ch channel.Channel, m channel.Inbound, status identity.ChatStatus, targetChan, targetAddr string) {
	verb := "Blocked"
	if status == identity.ChatStatusAllowed {
		verb = "Allowed"
	}
	if err := send(ctx, ch, m.Address, channel.Plain(verb+" DM "+targetChan+":"+targetAddr)); err != nil && ctx.Err() == nil {
		notSent(in.log, origin(ch, m.ID), err)
	}
}

func (in *intake) queueAllowedDM(ctx context.Context, ch channel.Channel, m channel.Inbound, policy identity.ChatPolicy, pendingText string) error {
	senderID := cmp.Or(policy.SenderID, policy.Address)
	session := dmSession(policy.Channel, senderID)
	return in.ledger.put(ctx, origin(ch, m.ID)+":allow", inputData{
		Kind:       kindMessage,
		Session:    session,
		Channel:    policy.Channel,
		Address:    policy.Address,
		User:       session,
		SenderID:   senderID,
		SenderName: policy.Title,
		Modality:   "text",
		Message:    dialog.TextMessage(dialog.User, pendingText),
	})
}

func (in *intake) acceptNode(ctx context.Context, ch channel.Channel, m channel.Inbound) error {
	user := identity.User{ID: in.place.owner, Owner: true}
	if m.Voice != nil {
		if in.speech == nil {
			return nil
		}
		text, err := in.speech.Transcribe(ctx, m.Voice.Audio, m.Voice.MimeType)
		if err != nil {
			return err
		}
		if strings.TrimSpace(text) == "" {
			return nil
		}
		return in.ledger.put(ctx, origin(ch, m.ID), inputData{
			Kind: kindMessage, Channel: "node", Address: m.Address, Node: m.Address, User: user.ID, Modality: "voice",
			Message: dialog.TextMessage(dialog.User, text),
		})
	}
	if m.Text == "" && len(m.Attachments) == 0 {
		return nil
	}
	text, err := in.redacted(ctx, m.Text)
	if err != nil {
		return err
	}
	mod := m.Modality
	if mod == "" {
		mod = "voice"
	}
	k := kindMessage
	if m.Delegated {
		k = kindTask
	}
	return in.ledger.put(ctx, origin(ch, m.ID), inputData{
		Kind: k, Channel: "node", Address: m.Address, Node: m.Address, User: user.ID, Modality: mod,
		Message: inboundMessage(text, m.Attachments),
	})
}

func (in *intake) syncOwnerTopic(ctx context.Context, channelName string, m channel.Inbound) (string, error) {
	if m.ParentAddress == "" {
		return m.ChatTitle, nil
	}
	if in.allowlist == nil {
		return m.ChatTitle, nil
	}
	existing, found, err := in.allowlist.ResolveChat(ctx, channelName, m.Address)
	if err != nil {
		return "", err
	}
	policy := identity.ChatPolicy{
		Channel:        channelName,
		Address:        m.Address,
		ParentAddress:  m.ParentAddress,
		Kind:           identity.ChatKindDM,
		Status:         identity.ChatStatusAllowed,
		Title:          m.ChatTitle,
		SenderID:       m.Sender,
		RequireMention: false,
	}
	if found {
		policy.Title = cmp.Or(policy.Title, existing.Title)
		policy.Prompt = existing.Prompt
		policy.SenderID = cmp.Or(policy.SenderID, existing.SenderID)
		if existing.Title == policy.Title &&
			existing.ParentAddress == policy.ParentAddress &&
			existing.Kind == policy.Kind &&
			existing.Status == policy.Status &&
			existing.SenderID == policy.SenderID &&
			!existing.RequireMention {
			return policy.Title, nil
		}
	}
	if err := in.allowlist.PutChat(ctx, policy); err != nil {
		return "", err
	}
	return policy.Title, nil
}

func (in *intake) ownerTopicMeta(ctx context.Context, channelName string, m channel.Inbound) (session, title string, err error) {
	if m.ParentAddress == "" {
		return "", "", nil
	}
	title, err = in.syncOwnerTopic(ctx, channelName, m)
	if err != nil {
		return "", "", err
	}
	return ownerTopicSession(channelName, m.Address), title, nil
}

func (in *intake) acceptOwner(ctx context.Context, ch channel.Channel, m channel.Inbound, user identity.User) error {
	session, chatTitle, err := in.ownerTopicMeta(ctx, ch.Name(), m)
	if err != nil {
		return err
	}
	if session != "" && isEmptyRoomUpdate(m) {
		return nil
	}
	switch {
	case m.Voice != nil:
		return in.acceptVoice(ctx, ch, m, user, session, chatTitle)
	case m.Reaction != nil:
		return in.acceptOwnerReaction(ctx, ch, m, user, session, chatTitle)
	case m.AttachmentError != "":
		return in.tellReply(ctx, ch, m, m.AttachmentError)
	case m.Text == "" && len(m.Attachments) == 0 && m.MediaMeta == "":
		return in.tellOnlyText(ctx, ch, m)
	}
	return in.acceptOwnerText(ctx, ch, m, user, session, chatTitle)
}

func (in *intake) acceptOwnerText(ctx context.Context, ch channel.Channel, m channel.Inbound, user identity.User, session, chatTitle string) error {
	if c, ok := in.commands[m.Command]; m.Command != "" && ok {
		return in.command(ctx, ch, m, user, c, m.Words)
	}
	text, err := in.redacted(ctx, m.Text)
	if err != nil {
		return err
	}
	return in.ledger.put(ctx, origin(ch, m.ID), inputData{
		Kind:          kindMessage,
		Session:       session,
		Channel:       ch.Name(),
		Address:       m.Address,
		ParentAddress: m.ParentAddress,
		ChatTitle:     chatTitle,
		User:          user.ID,
		Modality:      "text",
		Command:       m.Command,
		MessageID:     m.MessageID,
		Reply:         toReplyData(m.Reply),
		MediaMeta:     m.MediaMeta,
		Message:       inboundMessage(text, m.Attachments),
	})
}

func (in *intake) acceptOwnerReaction(ctx context.Context, ch channel.Channel, m channel.Inbound, user identity.User, session, chatTitle string) error {
	return in.ledger.put(ctx, origin(ch, m.ID), inputData{
		Kind:          kindMessage,
		Session:       session,
		Channel:       ch.Name(),
		Address:       m.Address,
		ParentAddress: m.ParentAddress,
		ChatTitle:     chatTitle,
		User:          user.ID,
		Modality:      "text",
		MessageID:     m.MessageID,
		Reaction:      toReactionData(m.Reaction),
		Message:       dialog.TextMessage(dialog.User, ""),
	})
}

func inboundMessage(text string, attachments []channel.Attachment) dialog.Message {
	if len(attachments) == 0 {
		return dialog.TextMessage(dialog.User, text)
	}
	parts := make([]dialog.Part, 0, len(attachments)+1)
	if text != "" {
		parts = append(parts, dialog.Part{Type: dialog.Text, Content: text})
	}
	for _, a := range attachments {
		parts = append(parts, dialog.Part{
			Type:     dialog.Blob,
			Name:     a.Name,
			MimeType: a.MimeType,
			Data:     a.Data,
		})
	}
	return dialog.Message{Role: dialog.User, Parts: parts}
}

// redacted returns the text of a message that calls no command without the secrets of the commands, which keep them.
func (in *intake) redacted(ctx context.Context, text string) (string, error) {
	for _, c := range in.commands {
		if r, ok := c.(command.Redactor); ok {
			var err error
			if text, err = r.Redact(ctx, text); err != nil {
				return "", err
			}
		}
	}
	return text, nil
}

func (in *intake) acceptVoice(ctx context.Context, ch channel.Channel, m channel.Inbound, user identity.User, session, chatTitle string) error {
	if in.speech == nil {
		return in.tellOnlyText(ctx, ch, m)
	}
	text, err := in.speech.Transcribe(ctx, m.Voice.Audio, m.Voice.MimeType)
	if err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" {
		return in.tellOnlyText(ctx, ch, m)
	}
	in.maybeAutoEnrollVoiceprint(ctx, m.Voice.Audio, m.Voice.MimeType, user)
	return in.ledger.put(ctx, origin(ch, m.ID), inputData{
		Kind:          kindMessage,
		Session:       session,
		Channel:       ch.Name(),
		Address:       m.Address,
		ParentAddress: m.ParentAddress,
		ChatTitle:     chatTitle,
		User:          user.ID,
		Modality:      "voice",
		MessageID:     m.MessageID,
		Reply:         toReplyData(m.Reply),
		Message:       dialog.TextMessage(dialog.User, text),
	})
}

func (in *intake) maybeAutoEnrollVoiceprint(ctx context.Context, audio []byte, mimeType string, user identity.User) {
	if len(user.Voiceprint) > 0 || in.speech == nil {
		return
	}
	emb, durMs, err := in.speech.ExtractVoiceprint(ctx, audio, mimeType, "")
	if err != nil {
		in.log.Warn("auto-enroll owner voiceprint extract failed", "error", err)
		return
	}
	if len(emb) == 0 || durMs < minAutoEnrollVoiceprintMs {
		return
	}
	if err := in.identity.SetVoiceprint(ctx, user.ID, speech.EncodeVoiceprint(emb)); err != nil {
		in.log.Warn("auto-enroll owner voiceprint save failed", "error", err)
		return
	}
	if _, err := in.speech.SetOwnerVoiceprint(ctx, emb, 0); err != nil {
		in.log.Warn("auto-enroll owner voiceprint sync failed", "error", err)
	}
}

func (in *intake) acceptPress(ctx context.Context, ch channel.Channel, m channel.Inbound, user identity.User, byOwner bool) error {
	if !byOwner {
		return nil
	}
	switch p := m.Press.(type) {
	case channel.ApprovalPress:
		session, turnCh, turnAddr := in.ledger.approvalOrigin(p.ID)
		if session == mainSession {
			session = ""
		}
		return in.ledger.put(ctx, origin(ch, m.ID), inputData{
			Kind:       kindApproval,
			Session:    session,
			Channel:    cmp.Or(turnCh, ch.Name()),
			Address:    cmp.Or(turnAddr, m.Address),
			User:       user.ID,
			ApprovalID: p.ID,
			Approved:   p.Approved,
		})
	case channel.ChoicePress:
		if rest, ok := strings.CutPrefix(p.ID, "chatallow:"); ok {
			return in.decideDM(ctx, ch, m, rest, true)
		}
		if rest, ok := strings.CutPrefix(p.ID, "chatblock:"); ok {
			return in.decideDM(ctx, ch, m, rest, false)
		}
		name, argument, found := strings.Cut(p.ID, ":")
		if c, ok := in.commands[name]; found && ok {
			return in.command(ctx, ch, m, user, c, []string{argument})
		}
		if label, ok := strings.CutPrefix(p.ID, channel.SayChoicePrefix); ok && strings.TrimSpace(label) != "" {
			session, chatTitle, err := in.ownerTopicMeta(ctx, ch.Name(), m)
			if err != nil {
				return err
			}
			return in.ledger.put(ctx, origin(ch, m.ID), inputData{
				Kind:          kindMessage,
				Session:       session,
				Channel:       ch.Name(),
				Address:       m.Address,
				ParentAddress: m.ParentAddress,
				ChatTitle:     chatTitle,
				User:          user.ID,
				Modality:      "text",
				MessageID:     m.MessageID,
				Message:       dialog.TextMessage(dialog.User, "[button press: "+strings.TrimSpace(label)+"]"),
			})
		}
	}
	return nil
}

// tellOnlyText sends the fixed onlyText reply to the owner and, if that fails, notes it in the journal so the model
// decides what to do next.
func (in *intake) tellOnlyText(ctx context.Context, ch channel.Channel, m channel.Inbound) error {
	return in.tellReply(ctx, ch, m, onlyText)
}

func (in *intake) tellReply(ctx context.Context, ch channel.Channel, m channel.Inbound, reply string) error {
	err := send(ctx, ch, m.Address, reply)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return err
	}
	notSent(in.log, origin(ch, m.ID), err)
	text := said.Text{
		said.Ours(`The reply "` + reply + `" to a message of your owner was not sent: `),
		said.Theirs(err.Error()),
	}.Framed()
	return in.ledger.put(ctx, failureOrigin+origin(ch, m.ID), in.place.input(kindNotice, text))
}

// command appends to the journal the call of the command c of the core with the words, made by the message or press
// m of the owner user in ch. A command that keeps a secret is given the words first, and the journal the words it
// returned: no secret of a call reaches the journal.
func (in *intake) command(ctx context.Context, ch channel.Channel, m channel.Inbound, user identity.User, c command.Command, words []string) error {
	if keeper, ok := c.(command.Keeper); ok {
		var err error
		if words, err = keeper.Keep(ctx, words); err != nil {
			return err
		}
	}
	session, chatTitle, err := in.ownerTopicMeta(ctx, ch.Name(), m)
	if err != nil {
		return err
	}
	return in.ledger.put(ctx, origin(ch, m.ID), inputData{
		Kind:          kindCommand,
		Session:       session,
		Channel:       ch.Name(),
		Address:       m.Address,
		ParentAddress: m.ParentAddress,
		ChatTitle:     chatTitle,
		User:          user.ID,
		Command:       c.Name(),
		Words:         words,
	})
}

// origin returns the origin of the inbound message id of the channel ch: <channel>:<message id>.
func origin(ch channel.Channel, id string) string {
	return ch.Name() + ":" + id
}

func (in *intake) noteOwnerLanguage(ctx context.Context, user identity.User, byOwner bool, raw string) error {
	if !byOwner {
		return nil
	}
	lang := strings.TrimSpace(raw)
	if lang == "" || lang == user.Language {
		return nil
	}
	if err := in.identity.SetLanguage(ctx, user.ID, lang); err != nil {
		return err
	}
	in.ledger.setOwnerLanguage(lang)
	return nil
}
