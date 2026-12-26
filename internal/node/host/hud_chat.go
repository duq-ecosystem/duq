package host

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	hudSendMaxBodyBytes  = 25 << 20
	hudSendMaxMediaBytes = 20 << 20
	hudSendMaxFiles      = 10
)

type hudSendAttachment struct {
	name     string
	mimeType string
	data     []byte
}

func (s *HudServer) handleSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if strings.TrimSpace(s.cfg.ClientOrigin) == "" || s.cfg.Transport == nil {
		writeHUDError(w, http.StatusServiceUnavailable, "core client origin not configured")
		return
	}
	id, text, atts, status, errMsg := parseMultipartSend(w, r)
	if errMsg != "" {
		writeHUDError(w, status, errMsg)
		return
	}
	payload := encodeProtoSendMessage(id, text, atts)
	endpoint := strings.TrimRight(s.cfg.ClientOrigin, "/") + "/duq.client.v1.ClientService/SendMessage"
	req, err := s.newClientRequest(r.Context(), endpoint, "application/proto", bytes.NewReader(payload))
	if err != nil {
		writeHUDError(w, http.StatusInternalServerError, err.Error())
		return
	}
	resp, err := (&http.Client{Transport: s.cfg.Transport}).Do(req) //nolint:gosec // G704: ClientOrigin is the paired core HTTPS URL from node config.
	if err != nil {
		writeHUDError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer closeQuietly(resp.Body)
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if readErr != nil {
		raw = nil
	}
	if resp.StatusCode != http.StatusOK {
		writeHUDError(w, upstreamStatus(resp.StatusCode), connectErrorText(raw, resp.Status))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	writeJSONBytes(w, []byte(`{"ok":true}`))
}

func parseMultipartSend(w http.ResponseWriter, r *http.Request) (id, text string, atts []hudSendAttachment, status int, errMsg string) {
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

func collectMultipartPart(part *multipart.Part, id, text *string, atts *[]hudSendAttachment, totalBytes, status *int) string {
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

func readMultipartAttachment(part *multipart.Part, totalBytes *int, count int) (hudSendAttachment, int, string) {
	defer closeQuietly(part)
	if count >= hudSendMaxFiles {
		return hudSendAttachment{}, http.StatusBadRequest, "too many attachments"
	}
	rem := hudSendMaxMediaBytes - *totalBytes
	if rem <= 0 {
		return hudSendAttachment{}, http.StatusRequestEntityTooLarge, "attachments exceed 20 MiB limit"
	}
	data, err := io.ReadAll(io.LimitReader(part, int64(rem+1)))
	if err != nil {
		return hudSendAttachment{}, http.StatusBadRequest, err.Error()
	}
	if len(data) > rem {
		return hudSendAttachment{}, http.StatusRequestEntityTooLarge, "attachments exceed 20 MiB limit"
	}
	if len(data) == 0 {
		return hudSendAttachment{}, http.StatusBadRequest, "attachment is empty"
	}
	*totalBytes += len(data)
	name := filepath.Base(strings.TrimSpace(part.FileName()))
	if name == "" || name == "." || name == "/" {
		name = "attachment"
	}
	return hudSendAttachment{
		name:     name,
		mimeType: resolveHudMime(name, part.Header.Get("Content-Type"), data),
		data:     data,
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
	if strings.TrimSpace(s.cfg.ClientOrigin) == "" || s.cfg.Transport == nil {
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
	payload := encodeProtoGetTurnMedia(turn, int32(idx)) //nolint:gosec // bounded non-negative attachment index.
	endpoint := strings.TrimRight(s.cfg.ClientOrigin, "/") + "/duq.client.v1.ClientService/GetTurnMedia"
	req, err := s.newClientRequest(ctx, endpoint, "application/proto", bytes.NewReader(payload))
	if err != nil {
		return "", nil, http.StatusInternalServerError, err.Error()
	}
	resp, err := (&http.Client{Transport: s.cfg.Transport}).Do(req) //nolint:gosec // G704: ClientOrigin is the paired core HTTPS URL from node config.
	if err != nil {
		return "", nil, http.StatusBadGateway, err.Error()
	}
	defer closeQuietly(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", nil, http.StatusNotFound, ""
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, hudSendMaxBodyBytes))
	if err != nil {
		return "", nil, http.StatusBadGateway, err.Error()
	}
	_, mimeType, data, err := decodeProtoTurnMedia(raw)
	if err != nil {
		return "", nil, http.StatusBadGateway, err.Error()
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	return mimeType, data, http.StatusOK, ""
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

func upstreamStatus(code int) int {
	if code >= 400 && code < 500 {
		return code
	}
	return http.StatusBadGateway
}

func connectErrorText(raw []byte, fallback string) string {
	var ce struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &ce) == nil && strings.TrimSpace(ce.Message) != "" {
		return ce.Message
	}
	return fallback
}

func encodeProtoSendMessage(id, text string, atts []hudSendAttachment) []byte {
	var out []byte
	if id != "" {
		out = appendProtoBytes(out, 1, []byte(id))
	}
	if text != "" {
		out = appendProtoBytes(out, 2, []byte(text))
	}
	for _, a := range atts {
		var sub []byte
		if a.name != "" {
			sub = appendProtoBytes(sub, 1, []byte(a.name))
		}
		if a.mimeType != "" {
			sub = appendProtoBytes(sub, 2, []byte(a.mimeType))
		}
		if len(a.data) > 0 {
			sub = appendProtoBytes(sub, 3, a.data)
		}
		out = appendProtoBytes(out, 3, sub)
	}
	return out
}

func encodeProtoGetTurnMedia(turn int64, index int32) []byte {
	var out []byte
	if turn > 0 {
		out = appendProtoVarint(out, 1, uint64(turn))
	}
	if index > 0 {
		out = appendProtoVarint(out, 2, uint64(index))
	}
	return out
}

func appendProtoVarint(dst []byte, field int, val uint64) []byte {
	dst = binary.AppendUvarint(dst, uint64(field<<3)) //nolint:gosec // small constant field numbers.
	return binary.AppendUvarint(dst, val)
}

func appendProtoBytes(dst []byte, field int, val []byte) []byte {
	dst = binary.AppendUvarint(dst, uint64(field<<3|2)) //nolint:gosec // small constant field numbers.
	dst = binary.AppendUvarint(dst, uint64(len(val)))
	return append(dst, val...)
}

func decodeProtoTurnMedia(raw []byte) (name, mimeType string, data []byte, err error) {
	i := 0
	for i < len(raw) {
		tag, n := binary.Uvarint(raw[i:])
		if n <= 0 {
			return "", "", nil, errors.New("invalid protobuf tag")
		}
		i += n
		switch tag & 7 {
		case 2:
			val, next, bErr := readProtoBytes(raw[i:])
			if bErr != nil {
				return "", "", nil, bErr
			}
			i += next
			switch tag >> 3 {
			case 1:
				name = string(val)
			case 2:
				mimeType = string(val)
			case 3:
				data = val
			}
		case 0:
			_, m := binary.Uvarint(raw[i:])
			if m <= 0 {
				return "", "", nil, errors.New("invalid protobuf varint")
			}
			i += m
		default:
			return "", "", nil, errors.New("unsupported protobuf wire type")
		}
	}
	return name, mimeType, data, nil
}

func readProtoBytes(raw []byte) ([]byte, int, error) {
	ln, m := binary.Uvarint(raw)
	rem := len(raw) - m
	if m <= 0 || rem < 0 || ln > uint64(rem) {
		return nil, 0, errors.New("invalid protobuf length")
	}
	end := m + int(ln) //nolint:gosec // bounds checked above.
	return raw[m:end], end, nil
}
