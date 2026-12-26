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
	data, errMsg := s.decodePayload(args)
	if errMsg != "" {
		return tools.Result{Content: sendFileTool + ": " + errMsg, IsError: true}, nil
	}
	name := filepath.Base(strings.TrimSpace(args.Filename))
	if name == "" || name == "." || name == "/" {
		return tools.Result{Content: "send_file: filename is required", IsError: true}, nil
	}
	mimeType := resolveMime(name, args.MimeType, args.Content != "")
	att := channel.Attachment{Name: name, MimeType: mimeType, Data: data}
	if isPhotoMime(mimeType) && !args.AsDocument {
		if err := target.sender.SendPhoto(ctx, target.address, att, args.Caption); err != nil {
			return tools.Result{Content: "send_file: " + err.Error(), IsError: true}, nil //nolint:nilerr // delivery failure is reported to the model.
		}
		return tools.Result{Content: fmt.Sprintf("sent photo %s (%s, %d bytes)", name, mimeType, len(data))}, nil
	}
	if err := target.sender.SendDocument(ctx, target.address, att, args.Caption); err != nil {
		return tools.Result{Content: "send_file: " + err.Error(), IsError: true}, nil //nolint:nilerr // delivery failure is reported to the model.
	}
	return tools.Result{Content: fmt.Sprintf("sent file %s (%s, %d bytes)", name, mimeType, len(data))}, nil
}

func (s sendFile) decodePayload(args sendFileArgs) ([]byte, string) {
	hasText := args.Content != ""
	hasB64 := args.DataBase64 != ""
	if hasText == hasB64 {
		return nil, "provide exactly one of content or data_base64"
	}
	var data []byte
	if hasText {
		data = []byte(args.Content)
	} else {
		var err error
		data, err = base64.StdEncoding.DecodeString(strings.TrimSpace(args.DataBase64))
		if err != nil {
			return nil, "invalid data_base64: " + err.Error()
		}
	}
	if len(data) == 0 {
		return nil, "file data is empty"
	}
	if len(data) > s.maxBytes {
		return nil, fmt.Sprintf("file is too large (%d bytes; limit is %d bytes)", len(data), s.maxBytes)
	}
	return data, ""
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
