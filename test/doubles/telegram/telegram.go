// Package telegram is a double of the Telegram Bot API for tests: it serves getMe (the bot duq_bot), getUpdates, and
// sendMessage, delivers the updates a test gives it, and records every message the bot sends. No call waits by time:
// a getUpdates with updates to deliver, or with the timeout 0, is answered at once, any other when an update arrives.
package telegram

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/mymmrac/telego"
)

// lastUpdateID numbers the updates of every double in the test binary, so that no two tests share an update.
var lastUpdateID atomic.Int64

// NextUpdateID returns an update identifier no other update of this test binary has.
func NextUpdateID() int {
	return int(lastUpdateID.Add(1))
}

// Message is one recorded sendMessage call.
type Message struct {
	ChatID    int64
	Text      string
	ParseMode string
}

// Double is a running Telegram double.
type Double struct {
	server *httptest.Server
	sent   chan Message
	quit   chan struct{}

	mu sync.Mutex
	// pending holds the updates not yet confirmed by an offset above their identifier, in order.
	pending []telego.Update
	// again holds the updates of AddTwice that are answered once more, whatever the offset.
	again []telego.Update
	// twice marks the updates of AddTwice that have not been answered yet.
	twice map[int]bool
	// changed is closed and replaced whenever an update is added.
	changed      chan struct{}
	failNext     int
	failNextSend int
	rejectTokens bool
	// refused holds the tokens every call with which is answered with 401.
	refused map[string]bool
}

// Start starts a double that listens on addr (host:port) and stops it at the end of the test.
func Start(t *testing.T, addr string) *Double {
	t.Helper()
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	d := &Double{
		sent:    make(chan Message, 1000),
		quit:    make(chan struct{}),
		twice:   map[int]bool{},
		refused: map[string]bool{},
		changed: make(chan struct{}),
	}
	d.server = httptest.NewUnstartedServer(http.HandlerFunc(d.serve))
	if err := d.server.Listener.Close(); err != nil {
		t.Fatal(err)
	}
	d.server.Listener = listener
	d.server.Start()
	t.Cleanup(func() {
		close(d.quit)
		d.server.Close()
	})
	return d
}

// URL is the base URL of the double, the value of DUQ_TELEGRAM_API_URL.
func (d *Double) URL() string {
	return d.server.URL
}

// Port is the port the double listens on.
func (d *Double) Port() string {
	return d.server.URL[strings.LastIndex(d.server.URL, ":")+1:]
}

// Add delivers update in the answers to getUpdates until an offset confirms it.
func (d *Double) Add(update telego.Update) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.pending = append(d.pending, update)
	d.notify()
}

// AddTwice delivers update like Add, and then once more in a later answer, as Telegram does when it has not seen the
// confirmation.
func (d *Double) AddTwice(update telego.Update) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.pending = append(d.pending, update)
	d.twice[update.UpdateID] = true
	d.notify()
}

// FailNext makes the next getUpdates answer with the HTTP status.
func (d *Double) FailNext(status int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.failNext = status
}

// FailNextSend makes the next sendMessage answer with the HTTP status; that message is not recorded.
func (d *Double) FailNextSend(status int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.failNextSend = status
}

// RejectToken makes every call answer with 401, as Telegram does for a token it does not know.
func (d *Double) RejectToken() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.rejectTokens = true
}

// Refuse makes every call with token answer with 401.
func (d *Double) Refuse(token string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.refused[token] = true
}

// Sent delivers every recorded sendMessage, in order.
func (d *Double) Sent() <-chan Message {
	return d.sent
}

// notify wakes the getUpdates calls that wait; the caller holds d.mu.
func (d *Double) notify() {
	close(d.changed)
	d.changed = make(chan struct{})
}

func (d *Double) serve(w http.ResponseWriter, r *http.Request) {
	method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	if !strings.HasPrefix(r.URL.Path, "/bot") {
		http.NotFound(w, r)
		return
	}
	token := strings.TrimPrefix(r.URL.Path[:strings.LastIndex(r.URL.Path, "/")], "/bot")
	d.mu.Lock()
	reject := d.rejectTokens || d.refused[token]
	d.mu.Unlock()
	if reject {
		answerError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	switch method {
	case "getMe":
		answer(w, telego.User{ID: 1, IsBot: true, FirstName: "Duq", Username: "duq_bot"})
	case "getUpdates":
		d.getUpdates(w, r)
	case "sendMessage":
		d.sendMessage(w, r)
	default:
		answerError(w, http.StatusNotFound, "Not Found")
	}
}

func (d *Double) getUpdates(w http.ResponseWriter, r *http.Request) {
	var params telego.GetUpdatesParams
	if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
		answerError(w, http.StatusBadRequest, err.Error())
		return
	}
	for {
		d.mu.Lock()
		if d.failNext != 0 {
			status := d.failNext
			d.failNext = 0
			d.mu.Unlock()
			w.WriteHeader(status)
			return
		}
		updates := d.take(params.Offset)
		changed := d.changed
		d.mu.Unlock()
		if len(updates) > 0 || params.Timeout == 0 {
			answer(w, updates)
			return
		}
		select {
		case <-changed:
		case <-r.Context().Done():
			return
		case <-d.quit:
			return
		}
	}
}

// take drops the updates that offset confirms and returns those to answer; the caller holds d.mu.
func (d *Double) take(offset int) []telego.Update {
	updates := d.again
	d.again = nil
	var kept []telego.Update
	for _, u := range d.pending {
		if u.UpdateID < offset {
			continue
		}
		kept = append(kept, u)
		updates = append(updates, u)
		if d.twice[u.UpdateID] {
			delete(d.twice, u.UpdateID)
			d.again = append(d.again, u)
		}
	}
	d.pending = kept
	return updates
}

func (d *Double) sendMessage(w http.ResponseWriter, r *http.Request) {
	var params telego.SendMessageParams
	if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
		answerError(w, http.StatusBadRequest, err.Error())
		return
	}
	d.mu.Lock()
	status := d.failNextSend
	d.failNextSend = 0
	d.mu.Unlock()
	if status != 0 {
		answerError(w, status, http.StatusText(status))
		return
	}
	d.sent <- Message{ChatID: params.ChatID.ID, Text: params.Text, ParseMode: params.ParseMode}
	answer(w, telego.Message{MessageID: 1, Chat: telego.Chat{ID: params.ChatID.ID, Type: "private"}, Text: params.Text})
}

func answer(w http.ResponseWriter, result any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": result}); err != nil {
		panic(err)
	}
}

func answerError(w http.ResponseWriter, status int, description string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(map[string]any{"ok": false, "error_code": status, "description": description}); err != nil {
		panic(err)
	}
}

// Text is a text message from the user userID in the chat chatID of the given type ("private", "group").
func Text(userID, chatID int64, chatType, text string) telego.Update {
	return telego.Update{
		UpdateID: NextUpdateID(),
		Message: &telego.Message{
			MessageID: 1,
			From:      &telego.User{ID: userID, FirstName: "User"},
			Chat:      telego.Chat{ID: chatID, Type: chatType},
			Text:      text,
		},
	}
}

// Photo is a photo without a caption from the user userID in that user's private chat.
func Photo(userID int64) telego.Update {
	return telego.Update{
		UpdateID: NextUpdateID(),
		Message: &telego.Message{
			MessageID: 1,
			From:      &telego.User{ID: userID, FirstName: "User"},
			Chat:      telego.Chat{ID: userID, Type: "private"},
			Photo:     []telego.PhotoSize{{FileID: "photo", FileUniqueID: "photo", Width: 1, Height: 1}},
		},
	}
}

// PressStart is the message "/start" that the user userID with the first name sends by pressing Start in the bot.
func PressStart(userID int64, firstName string) telego.Update {
	return telego.Update{
		UpdateID: NextUpdateID(),
		Message: &telego.Message{
			MessageID: 1,
			From:      &telego.User{ID: userID, FirstName: firstName},
			Chat:      telego.Chat{ID: userID, Type: "private"},
			Text:      "/start",
		},
	}
}
