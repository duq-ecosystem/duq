package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/duq-ecosystem/duq/internal/channel"
	nodechannel "github.com/duq-ecosystem/duq/internal/channel/node"
	"github.com/duq-ecosystem/duq/internal/client"
	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

type clientMessenger struct {
	nodeCh     *nodechannel.Channel
	nodesStore nodes.Store
	maxBytes   int
}

func (m clientMessenger) SendMessage(ctx context.Context, msg client.InboundMessage) error {
	if m.nodeCh == nil {
		return connectors.ActionRefusalError{Text: "node channel is not running"}
	}
	nodeAuth, ok := strings.CutPrefix(client.AuthHeader(ctx), "node ")
	if !ok {
		return connectors.ActionRefusalError{Text: "node authentication is required"}
	}
	ref, _, ok := strings.Cut(nodeAuth, ":")
	if !ok {
		return connectors.ActionRefusalError{Text: "invalid node authentication"}
	}
	nodeName, err := resolveNodeAuthName(ctx, m.nodesStore, strings.TrimSpace(ref))
	if err != nil {
		return connectors.ActionRefusalError{Text: "unknown node"}
	}
	text := strings.TrimSpace(msg.Text)
	if text == "" && len(msg.Attachments) == 0 {
		return connectors.ActionRefusalError{Text: "message text or attachment is required"}
	}
	atts, err := sanitizeAttachments(msg.Attachments, m.maxBytes)
	if err != nil {
		return err
	}
	id := strings.TrimSpace(msg.ID)
	if id == "" {
		var raw [16]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return err
		}
		id = hex.EncodeToString(raw[:])
	}
	return m.nodeCh.EnqueueInbound(ctx, channel.Inbound{
		ID:          id,
		Sender:      "owner",
		Address:     nodeName.String(),
		Modality:    "text",
		Text:        text,
		Attachments: atts,
	})
}

func sanitizeAttachments(in []client.MessageAttachment, maxBytes int) ([]channel.Attachment, error) {
	if len(in) == 0 {
		return nil, nil
	}
	var total int
	out := make([]channel.Attachment, 0, len(in))
	for _, a := range in {
		if len(a.Data) == 0 {
			return nil, connectors.ActionRefusalError{Text: "attachment data is empty"}
		}
		total += len(a.Data)
		if maxBytes > 0 && total > maxBytes {
			return nil, connectors.ActionRefusalError{Text: fmt.Sprintf("attachments exceed limit of %d bytes", maxBytes)}
		}
		name := filepath.Base(strings.TrimSpace(a.Name))
		if name == "" || name == "." || name == "/" {
			name = "attachment"
		}
		out = append(out, channel.Attachment{
			Name:     name,
			MimeType: resolveAttachmentMime(name, a.MimeType, a.Data),
			Data:     a.Data,
		})
	}
	return out, nil
}

func resolveAttachmentMime(name, declared string, data []byte) string {
	if declared != "" {
		base, _, _ := strings.Cut(declared, ";")
		if trimmed := strings.ToLower(strings.TrimSpace(base)); trimmed != "" && trimmed != "application/octet-stream" {
			return trimmed
		}
	}
	if ext := filepath.Ext(name); ext != "" {
		if byExt := mime.TypeByExtension(ext); byExt != "" {
			base, _, _ := strings.Cut(byExt, ";")
			return strings.ToLower(strings.TrimSpace(base))
		}
	}
	return http.DetectContentType(data)
}
