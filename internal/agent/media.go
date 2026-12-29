package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"path/filepath"
	"strings"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/toolschema"
)

const (
	sendFileTool        = "send_file"
	sendFileDescription = "Send a file or image to the owner in the active chat. Provide filename and either content (UTF-8 text) or data_base64 (base64-encoded binary data). Images (jpeg/png/webp) are sent as photos unless as_document is true."
)

type mediaSenderKey struct{}

type mediaTarget struct {
	sender  channel.MediaSender
	address string
}

func withMediaSender(ctx context.Context, sender channel.MediaSender, address string) context.Context {
	return context.WithValue(ctx, mediaSenderKey{}, mediaTarget{sender: sender, address: address})
}

type sendFileArgs struct {
	Filename   string `json:"filename" jsonschema:"File name including extension (e.g. report.csv, chart.png)"`
	Content    string `json:"content,omitempty" jsonschema:"UTF-8 text content of the file (mutually exclusive with data_base64)"`
	DataBase64 string `json:"data_base64,omitempty" jsonschema:"Base64-encoded binary content (mutually exclusive with content)"`
	MimeType   string `json:"mime_type,omitempty" jsonschema:"Optional MIME type; inferred from filename when omitted"`
	Caption    string `json:"caption,omitempty" jsonschema:"Optional short caption shown with the photo or file"`
	AsDocument bool   `json:"as_document,omitempty" jsonschema:"Send an image as an uncompressed document instead of a photo"`
	Spoiler    bool   `json:"spoiler,omitempty" jsonschema:"Hide the photo behind a tap-to-reveal spoiler overlay"`
	ReplyTo    string `json:"reply_to,omitempty" jsonschema:"Optional platform message_id to reply to"`
}

// NewSendFile returns the built-in send_file tool bounded by maxBytes.
func NewSendFile(maxBytes int) (tools.Tool, error) {
	if maxBytes <= 0 {
		return tools.Tool{}, errors.New("agent: send_file maxBytes must be above zero")
	}
	schema, err := toolschema.For[sendFileArgs]()
	if err != nil {
		return tools.Tool{}, err
	}
	sf := sendFile{maxBytes: maxBytes, schema: schema}
	return tools.Tool{
		Name:        sendFileTool,
		Description: sendFileDescription,
		InputSchema: schema,
		Call:        sf.call,
	}, nil
}

type sendFile struct {
	maxBytes int
	schema   json.RawMessage
}

func (s sendFile) call(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
	reason, err := toolschema.Check(s.schema, raw)
	if err != nil {
		return tools.Result{}, err
	}
	if reason != "" {
		return tools.Result{Content: sendFileTool + ": " + reason, IsError: true}, nil
	}
	var args sendFileArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return tools.Result{Content: sendFileTool + ": " + err.Error(), IsError: true}, nil //nolint:nilerr // bad arguments from the model are an error result.
	}
	target, ok := ctx.Value(mediaSenderKey{}).(mediaTarget)
	if !ok || target.sender == nil {
		return tools.Result{Content: "send_file: the active channel does not support sending files or images", IsError: true}, nil
	}
	return s.deliver(ctx, target, args), nil
}

func (s sendFile) deliver(ctx context.Context, target mediaTarget, args sendFileArgs) tools.Result {
	name, mimeType, data, errMsg := decodeSendFilePayload(args, s.maxBytes)
	if errMsg != "" {
		return tools.Result{Content: sendFileTool + ": " + errMsg, IsError: true}
	}
	att := channel.Attachment{Name: name, MimeType: mimeType, Data: data}
	isPhoto := isPhotoMime(mimeType) && !args.AsDocument
	kind := "file"
	if isPhoto {
		kind = "photo"
	}
	if err := deliverMedia(ctx, target, att, isPhoto, args.Caption, args.Spoiler, strings.TrimSpace(args.ReplyTo)); err != nil {
		return tools.Result{Content: "send_file: " + err.Error(), IsError: true}
	}
	return tools.Result{Content: fmt.Sprintf("sent %s %s (%s, %d bytes)", kind, name, mimeType, len(data))}
}

func deliverMedia(ctx context.Context, target mediaTarget, att channel.Attachment, isPhoto bool, caption string, spoiler bool, replyTo string) error {
	if (isPhoto && spoiler) || replyTo != "" {
		if mos, ok := target.sender.(channel.MediaOptionSender); ok {
			if isPhoto {
				return mos.SendPhotoOptions(ctx, target.address, att, channel.PhotoOptions{
					Caption: caption,
					Spoiler: spoiler,
					ReplyTo: replyTo,
				})
			}
			return mos.SendDocumentOptions(ctx, target.address, att, channel.DocumentOptions{
				Caption: caption,
				ReplyTo: replyTo,
			})
		}
	}
	if isPhoto {
		return target.sender.SendPhoto(ctx, target.address, att, caption)
	}
	return target.sender.SendDocument(ctx, target.address, att, caption)
}

func decodeSendFilePayload(args sendFileArgs, maxBytes int) (name, mimeType string, data []byte, errMsg string) {
	hasText := args.Content != ""
	hasB64 := args.DataBase64 != ""
	if hasText == hasB64 {
		return "", "", nil, "provide exactly one of content or data_base64"
	}
	if hasText {
		data = []byte(args.Content)
	} else {
		var err error
		data, err = base64.StdEncoding.DecodeString(strings.TrimSpace(args.DataBase64))
		if err != nil {
			return "", "", nil, "invalid data_base64: " + err.Error()
		}
	}
	if len(data) == 0 {
		return "", "", nil, "file data is empty"
	}
	if maxBytes > 0 && len(data) > maxBytes {
		return "", "", nil, fmt.Sprintf("file is too large (%d bytes; limit is %d bytes)", len(data), maxBytes)
	}
	name = filepath.Base(strings.TrimSpace(args.Filename))
	if name == "" || name == "." || name == "/" {
		return "", "", nil, "filename is required"
	}
	return name, resolveMime(name, args.MimeType, hasText), data, ""
}

// TurnMediaRef describes one media attachment stored in a turn without carrying its raw bytes.
type TurnMediaRef struct {
	Index     int
	Name      string
	MimeType  string
	SizeBytes int64
	Role      string
}

// TurnMediaBlob holds the decoded binary payload and metadata of one turn attachment.
type TurnMediaBlob struct {
	Name     string
	MimeType string
	Data     []byte
}

type turnMediaEntry struct {
	ref  TurnMediaRef
	data []byte
}

// ExtractTurnMedia returns the raw attachment payload at index from turn t.
func ExtractTurnMedia(t journal.Turn, index int) (TurnMediaBlob, bool) {
	if index < 0 || len(t.Events) == 0 {
		return TurnMediaBlob{}, false
	}
	var in inputData
	if json.Unmarshal(t.Events[0].Data, &in) != nil {
		return TurnMediaBlob{}, false
	}
	entries := collectTurnMedia(t, in)
	if index >= len(entries) {
		return TurnMediaBlob{}, false
	}
	e := entries[index]
	return TurnMediaBlob{Name: e.ref.Name, MimeType: e.ref.MimeType, Data: e.data}, true
}

func summarizeTurnMedia(t journal.Turn, in inputData) []TurnMediaRef {
	entries := collectTurnMedia(t, in)
	if len(entries) == 0 {
		return nil
	}
	refs := make([]TurnMediaRef, len(entries))
	for i, e := range entries {
		refs[i] = e.ref
	}
	return refs
}

func collectTurnMedia(t journal.Turn, in inputData) []turnMediaEntry {
	var out []turnMediaEntry
	for _, b := range in.Message.Blobs() {
		out = append(out, turnMediaEntry{
			ref: TurnMediaRef{
				Index:     len(out),
				Name:      defaultBlobName(b.Name, b.MimeType),
				MimeType:  defaultBlobMime(b.MimeType),
				SizeBytes: int64(len(b.Data)),
				Role:      "user",
			},
			data: b.Data,
		})
	}
	for _, ev := range t.Events {
		if ev.Type != string(modelReplied) {
			continue
		}
		var d repliedData
		if json.Unmarshal(ev.Data, &d) != nil {
			continue
		}
		out = appendReplySendFiles(out, d.Message.Parts)
	}
	return out
}

func appendReplySendFiles(out []turnMediaEntry, parts []dialog.Part) []turnMediaEntry {
	failed := make(map[string]bool)
	for _, p := range parts {
		if p.Type == dialog.ToolResponse && p.IsError && p.ID != "" {
			failed[p.ID] = true
		}
	}
	for _, p := range parts {
		if p.Type != dialog.ToolCall || p.Name != sendFileTool || failed[p.ID] {
			continue
		}
		var args sendFileArgs
		if json.Unmarshal(p.Arguments, &args) != nil {
			continue
		}
		name, mimeType, data, errMsg := decodeSendFilePayload(args, 0)
		if errMsg != "" {
			continue
		}
		out = append(out, turnMediaEntry{
			ref: TurnMediaRef{
				Index:     len(out),
				Name:      name,
				MimeType:  mimeType,
				SizeBytes: int64(len(data)),
				Role:      "assistant",
			},
			data: data,
		})
	}
	return out
}

func defaultBlobName(name, mimeType string) string {
	if name != "" {
		return name
	}
	if strings.HasPrefix(strings.ToLower(mimeType), "image/") {
		return "photo.jpg"
	}
	return "attachment"
}

func defaultBlobMime(mimeType string) string {
	if mimeType != "" {
		return mimeType
	}
	return "application/octet-stream"
}

func resolveMime(name, declared string, isText bool) string {
	if declared != "" {
		base, _, _ := strings.Cut(declared, ";")
		return strings.ToLower(strings.TrimSpace(base))
	}
	if ext := filepath.Ext(name); ext != "" {
		if byExt := mime.TypeByExtension(ext); byExt != "" {
			base, _, _ := strings.Cut(byExt, ";")
			return strings.ToLower(strings.TrimSpace(base))
		}
	}
	if isText {
		return "text/plain"
	}
	return "application/octet-stream"
}

func isPhotoMime(mimeType string) bool {
	switch mimeType {
	case "image/jpeg", "image/png", "image/webp":
		return true
	default:
		return false
	}
}
