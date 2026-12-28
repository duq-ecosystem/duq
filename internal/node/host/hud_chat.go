package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"connectrpc.com/connect"

	clientv1 "github.com/duq-ecosystem/duq/internal/gen/duq/client/v1"
)

const (
	hudSendMaxBodyBytes  = 25 << 20
	hudSendMaxMediaBytes = 20 << 20
	hudSendMaxFiles      = 10
)

func (s *HudServer) handleSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	client, ok := s.clientService()
	if !ok {
		writeHUDError(w, http.StatusServiceUnavailable, "core client origin not configured")
		return
	}
	id, text, atts, status, errMsg := parseMultipartSend(w, r)
	if errMsg != "" {
		writeHUDError(w, status, errMsg)
		return
	}
	_, err := client.SendMessage(r.Context(), withNodeAuth(s, &clientv1.SendMessageRequest{
		Id:          id,
		Text:        text,
		Attachments: atts,
	}))
	if err != nil {
		code, msg := mapConnectError(err)
		writeHUDError(w, code, msg)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	writeJSONBytes(w, []byte(`{"ok":true}`))
}

func mapConnectError(err error) (int, string) {
	var connErr *connect.Error
	if !errors.As(err, &connErr) {
		return http.StatusBadGateway, err.Error()
	}
	msg := connErr.Message()
	if msg == "" {
		msg = connErr.Error()
	}
	return connectCodeToHTTP(connErr.Code()), msg
}

func connectCodeToHTTP(code connect.Code) int {
	switch code { //nolint:exhaustive // all other Connect codes map to 502 Bad Gateway.
	case connect.CodeInvalidArgument, connect.CodeOutOfRange:
		return http.StatusBadRequest
	case connect.CodeUnauthenticated:
		return http.StatusUnauthorized
	case connect.CodePermissionDenied:
		return http.StatusForbidden
	case connect.CodeNotFound:
		return http.StatusNotFound
	case connect.CodeAlreadyExists, connect.CodeAborted:
		return http.StatusConflict
	case connect.CodeFailedPrecondition:
		return http.StatusPreconditionFailed
	case connect.CodeResourceExhausted:
		return http.StatusTooManyRequests
	default:
		return http.StatusBadGateway
	}
}

func parseMultipartSend(w http.ResponseWriter, r *http.Request) (id, text string, atts []*clientv1.MessageAttachment, status int, errMsg string) {
	r.Body = http.MaxBytesReader(w, r.Body, hudSendMaxBodyBytes)
	mr, err := r.MultipartReader()
	if err != nil {
		return "", "", nil, http.StatusBadRequest, "invalid multipart form"
	}
	var totalBytes int
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", "", nil, http.StatusBadRequest, err.Error()
		}
		if errMsg = collectMultipartPart(part, &id, &text, &atts, &totalBytes, &status); errMsg != "" {
			return "", "", nil, status, errMsg
		}
	}
	if strings.TrimSpace(text) == "" && len(atts) == 0 {
		return "", "", nil, http.StatusBadRequest, "message text or file is required"
	}
	return id, text, atts, http.StatusOK, ""
}

func collectMultipartPart(part *multipart.Part, id, text *string, atts *[]*clientv1.MessageAttachment, totalBytes, status *int) string {
	switch part.FormName() {
	case "id":
		val, err := readMultipartField(part, 1024)
		if err != nil {
			*status = http.StatusBadRequest
			return err.Error()
		}
		*id = val
	case "text":
		val, err := readMultipartField(part, 256<<10)
		if err != nil {
			*status = http.StatusBadRequest
			return err.Error()
		}
		*text = val
	case "file":
		att, code, msg := readMultipartAttachment(part, totalBytes, len(*atts))
		if msg != "" {
			*status = code
			return msg
		}
		*atts = append(*atts, att)
	default:
		closeQuietly(part)
	}
	return ""
}

func readMultipartField(part *multipart.Part, limit int64) (string, error) {
	defer closeQuietly(part)
	b, err := io.ReadAll(io.LimitReader(part, limit))
	return string(b), err
}

func readMultipartAttachment(part *multipart.Part, totalBytes *int, count int) (*clientv1.MessageAttachment, int, string) {
	defer closeQuietly(part)
	if count >= hudSendMaxFiles {
		return nil, http.StatusBadRequest, "too many attachments"
	}
	rem := hudSendMaxMediaBytes - *totalBytes
	if rem <= 0 {
		return nil, http.StatusRequestEntityTooLarge, "attachments exceed 20 MiB limit"
	}
	data, err := io.ReadAll(io.LimitReader(part, int64(rem+1)))
	if err != nil {
		return nil, http.StatusBadRequest, err.Error()
	}
	if len(data) > rem {
		return nil, http.StatusRequestEntityTooLarge, "attachments exceed 20 MiB limit"
	}
	if len(data) == 0 {
		return nil, http.StatusBadRequest, "attachment is empty"
	}
	*totalBytes += len(data)
	name := filepath.Base(strings.TrimSpace(part.FileName()))
	if name == "" || name == "." || name == "/" {
		name = "attachment"
	}
	return &clientv1.MessageAttachment{
		Name:     name,
		MimeType: resolveHudMime(name, part.Header.Get("Content-Type"), data),
		Data:     data,
	}, http.StatusOK, ""
}

func resolveHudMime(name, declared string, data []byte) string {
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

func (s *HudServer) handleMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if _, ok := s.clientService(); !ok {
		http.NotFound(w, r)
		return
	}
	turn, idx, ok := parseMediaQuery(w, r)
	if !ok {
		return
	}
	mimeType, data, status, errMsg := s.fetchTurnMedia(r.Context(), turn, idx)
	if status != http.StatusOK {
		if status == http.StatusNotFound {
			http.NotFound(w, r)
			return
		}
		http.Error(w, errMsg, status)
		return
	}
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if _, err := w.Write(data); err != nil { //nolint:gosec // G705: attachment bytes served with X-Content-Type-Options: nosniff.
		return
	}
}

func parseMediaQuery(w http.ResponseWriter, r *http.Request) (int64, int, bool) {
	turn, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("turn")), 10, 64)
	if err != nil || turn <= 0 {
		http.Error(w, "invalid turn", http.StatusBadRequest)
		return 0, 0, false
	}
	idx, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("index")))
	if err != nil || idx < 0 {
		http.Error(w, "invalid index", http.StatusBadRequest)
		return 0, 0, false
	}
	return turn, idx, true
}

func (s *HudServer) fetchTurnMedia(ctx context.Context, turn int64, idx int) (string, []byte, int, string) {
	client, ok := s.clientService()
	if !ok {
		return "", nil, http.StatusNotFound, ""
	}
	resp, err := client.GetTurnMedia(ctx, withNodeAuth(s, &clientv1.GetTurnMediaRequest{
		Turn:  turn,
		Index: int32(idx), //nolint:gosec // bounded non-negative attachment index.
	}))
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return "", nil, http.StatusNotFound, ""
		}
		return "", nil, http.StatusBadGateway, err.Error()
	}
	mimeType := resp.Msg.GetMimeType()
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	return mimeType, resp.Msg.GetData(), http.StatusOK, ""
}

func closeQuietly(c io.Closer) {
	if err := c.Close(); err != nil {
		_ = err
	}
}

func writeHUDError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	b, err := json.Marshal(struct {
		Error string `json:"error"`
	}{Error: msg})
	if err != nil {
		writeJSONBytes(w, []byte(`{"error":"internal error"}`))
		return
	}
	writeJSONBytes(w, b)
}
