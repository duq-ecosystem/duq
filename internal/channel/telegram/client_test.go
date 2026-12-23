package telegram

import (
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"testing"
	"time"

	initdata "github.com/telegram-mini-apps/init-data-golang"

	"github.com/duq-ecosystem/duq/internal/channel"
)

func TestPipelineSendClientAndSetClient(t *testing.T) {
	t.Parallel()
	c, r := recording(t, func(method string) (int, string) {
		if method == "sendRichMessage" {
			return http.StatusOK, `{"ok":true,"result":{"message_id":1}}`
		}
		return http.StatusOK, acknowledged
	})
	var shown channel.Channel = c
	clients, ok := shown.(channel.Clients)
	if !ok {
		t.Fatalf("the channel %T does not implement channel.Clients", c)
	}
	if err := clients.SendClient(t.Context(), "4242", "Needs key", "Open Duq", "https://abc.duq.example/#/connectors/srv"); err != nil {
		t.Fatalf("SendClient = %v", err)
	}
	if err := clients.SetClient(t.Context(), "4242", "Duq", "https://abc.duq.example"); err != nil {
		t.Fatalf("SetClient = %v", err)
	}
	calls := r.Calls()
	if len(calls) != 2 || calls[0].method != "sendRichMessage" || calls[1].method != "setChatMenuButton" {
		t.Fatalf("calls = %+v, want sendRichMessage then setChatMenuButton", calls)
	}
	wantMenu := map[string]any{
		"chat_id": float64(4242),
		"menu_button": map[string]any{
			"type":    "web_app",
			"text":    "Duq",
			"web_app": map[string]any{"url": "https://abc.duq.example"},
		},
	}
	if !reflect.DeepEqual(calls[1].body, wantMenu) {
		t.Errorf("setChatMenuButton body = %+v, want %+v", calls[1].body, wantMenu)
	}
}

func signTestInitData(t *testing.T, token string, at time.Time) string {
	t.Helper()
	userJSON := `{"id":4242,"first_name":"Owner"}`
	hash := initdata.Sign(map[string]string{"user": userJSON}, token, at)
	v := url.Values{}
	v.Set("user", userJSON)
	v.Set("auth_date", strconv.FormatInt(at.Unix(), 10))
	v.Set("hash", hash)
	return v.Encode()
}

func TestPipelineValidateLaunch(t *testing.T) {
	t.Parallel()
	a := Adapter(unreachableTransport{})
	const token = "123456:ABC-DEF1234ghIkl-zyx57W2v1u123ew11"
	signed := signTestInitData(t, token, time.Now())
	uid, err := a.ValidateLaunch(signed, token, time.Hour)
	if err != nil || uid != "4242" {
		t.Fatalf("ValidateLaunch = (%q, %v), want (4242, nil)", uid, err)
	}
	if _, err := a.ValidateLaunch(signed, "wrong-token", time.Hour); err == nil {
		t.Fatal("expected error for wrong token")
	}
	expired := signTestInitData(t, token, time.Now().Add(-2*time.Hour))
	if _, err := a.ValidateLaunch(expired, token, time.Hour); err == nil {
		t.Fatal("expected error for expired launch data")
	}
}
