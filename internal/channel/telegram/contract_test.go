package telegram

import (
	"encoding/json"
	"errors"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
)

// Pipeline: The registered channel adapters keep the contract.
// Pipeline: The channel Recovery contract signals once after a failed poll.
func TestPipelineTheChannelKeepsTheContractOfThePort(t *testing.T) {
	t.Parallel()
	channeltest.Contract(t, openContractPlatform)
}

// Pipeline: Optional rich interfaces pass channel contract suite
func TestPipelineOptionalRichInterfacesPassChannelContractSuite(t *testing.T) {
	t.Parallel()
	channeltest.RichContract(t, openContractPlatform)
}

func openContractPlatform(t *testing.T) (channel.Channel, channeltest.Platform) {
	t.Helper()
	p := &platform{t: t, updates: make(chan string)}
	p.recorder = &recorder{answer: p.answer}
	return through(t, p), p
}

// platform is Telegram as the contract of the port asks the platform's side of a channel: the transport of the
// channel, which answers its calls as the suite says and tells what was posted from the calls it recorded.
type platform struct {
	t        *testing.T
	recorder *recorder
	// updates are the updates delivered, each the JSON of one, taken by a getUpdates one at a time.
	updates chan string
	mu      sync.Mutex
	// arrivals are how many updates were delivered, polled the update the getUpdates under way returns, sent how many
	// messages Telegram took, refusal its answer to every send once it refuses them, and lost whether a send arrives.
	arrivals int
	polled   string
	sent     int
	refusal  string
	lost     bool
	failPoll bool
}

// FailPoll makes the next getUpdates call fail once.
func (p *platform) FailPoll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failPoll = true
}

// RoundTrip keeps a getUpdates waiting until an update is delivered or the call ends, fails a call that does not
// arrive, and records and answers every other.
func (p *platform) RoundTrip(req *http.Request) (*http.Response, error) {
	if path.Base(req.URL.Path) == "getUpdates" {
		p.mu.Lock()
		failPoll := p.failPoll
		p.failPoll = false
		p.mu.Unlock()
		if failPoll {
			return nil, errors.New("poll failed")
		}
		select {
		case update := <-p.updates:
			p.mu.Lock()
			p.polled = update
			p.mu.Unlock()
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}
	p.mu.Lock()
	lost := p.lost
	p.mu.Unlock()
	if lost {
		return nil, errors.New("no route to the Bot API")
	}
	return p.recorder.RoundTrip(req)
}

// answer answers a getUpdates with the update it waited for, a send with the message numbered from 101, or with the
// refusal once sends are refused, a draft as a server that fails, and every other call as done.
func (p *platform) answer(method string) (int, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if method == "getUpdates" {
		return http.StatusOK, `{"ok":true,"result":[` + p.polled + `]}`
	}
	if p.refusal != "" {
		return http.StatusBadRequest, p.refusal
	}
	switch {
	case method == "sendRichMessage", method == "sendPoll", method == "sendSticker",
		method == "sendAnimation", method == "sendPhoto", method == "sendDocument":
		p.sent++
		return http.StatusOK, `{"ok":true,"result":{"message_id":` + strconv.Itoa(100+p.sent) + `,"date":1,"chat":{"id":42,"type":"private"}}}`
	case method == "editMessageText":
		return http.StatusOK, `{"ok":true,"result":{"message_id":101,"date":1,"chat":{"id":42,"type":"private"}}}`
	case method == "getStickerSet":
		return http.StatusOK, `{"ok":true,"result":{"name":"duq_pack","title":"Duq","sticker_type":"regular","stickers":[{"file_id":"s1","file_unique_id":"u1","type":"regular","width":512,"height":512,"emoji":"🦆","set_name":"duq_pack"}]}}`
	case strings.HasSuffix(method, "Draft"):
		return http.StatusInternalServerError, `{"ok":false,"error_code":500,"description":"Internal Server Error"}`
	default:
		return http.StatusOK, acknowledged
	}
}

// encoded returns the JSON of v.
func (p *platform) encoded(v any) string {
	p.t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		p.t.Fatalf("json.Marshal(%+v) = %v; want nil", v, err)
	}
	return string(raw)
}

// number returns the number the decimal s is.
func (p *platform) number(s string) int64 {
	p.t.Helper()
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		p.t.Fatalf("strconv.ParseInt(%q) = %v; want nil", s, err)
	}
	return n
}

// Deliver delivers arrival as the update of a private chat that the next getUpdates returns: a message, numbered as
// the update, with the entity of its command, or the press of a button of the adapter's callback data, and returns
// the arrival under the identifier the adapter gives it.
func (p *platform) Deliver(arrival channel.Inbound) channel.Inbound {
	p.t.Helper()
	p.mu.Lock()
	p.arrivals++
	n := p.arrivals
	p.mu.Unlock()
	message := &telego.Message{MessageID: n, Date: 1, Chat: telego.Chat{ID: p.number(arrival.Address), Type: telego.ChatTypePrivate}}
	from := telego.User{ID: p.number(arrival.Sender), FirstName: "Owner"}
	update := telego.Update{UpdateID: n}
	query := &telego.CallbackQuery{ID: "q" + strconv.Itoa(n), From: from, Message: message}
	switch press := arrival.Press.(type) {
	case channel.ApprovalPress:
		query.Data = "ap:" + press.ID + ":" + map[bool]string{true: "1", false: "0"}[press.Approved]
		update.CallbackQuery = query
	case channel.ChoicePress:
		query.Data = "ch:" + press.ID
		update.CallbackQuery = query
	default:
		message.From, message.Text = &from, arrival.Text
		if arrival.Command != "" {
			message.Entities = commandEntity(0, len(units("/"+arrival.Command)))
		}
		update.Message = message
	}
	arrival.ID = arrival.Address + "/" + strconv.Itoa(n)
	arrival.ChatKind = "private"
	arrival.SenderName = "Owner"
	arrival.Addressed = true
	if update.CallbackQuery != nil {
		arrival.ID = "press/" + query.ID
	} else {
		arrival.MessageID = strconv.Itoa(n)
	}
	p.updates <- p.encoded(update)
	return arrival
}

// Refuse makes Telegram answer every later send as a request it will never take, with text as its description.
func (p *platform) Refuse(text string) {
	p.t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.refusal = `{"ok":false,"error_code":400,"description":` + p.encoded(text) + `}`
}

// Lose makes every later call fail before it reaches Telegram.
func (p *platform) Lose() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.lost = true
}

// Posted returns the number of messages Telegram took.
func (p *platform) Posted() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.sent
}

// TwoMessages returns a text longer than one rich message and shorter than two.
func (p *platform) TwoMessages() string {
	return strings.Repeat(line+"\n", 40)
}

// Offered returns the commands of the bot as the last recorded call that set or deleted them leaves them.
func (p *platform) Offered() []channel.Command {
	p.t.Helper()
	var offered []channel.Command
	for _, c := range p.recorder.Calls() {
		switch c.method {
		case "setMyCommands":
			var body struct {
				Commands []telego.BotCommand `json:"commands"`
			}
			if err := json.Unmarshal([]byte(p.encoded(c.body)), &body); err != nil {
				p.t.Fatalf("json.Unmarshal(%v) = %v; want nil", c.body, err)
			}
			offered = make([]channel.Command, 0, len(body.Commands))
			for _, command := range body.Commands {
				offered = append(offered, channel.Command{Name: command.Command, Description: command.Description})
			}
		case "deleteMyCommands":
			offered = nil
		}
	}
	return offered
}

// Buttons returns the labels of the inline buttons under the message numbered n of the messages Telegram took, as the
// recorded calls leave them: those of the send, or those of the last edit of the message's reply markup. The sends
// Telegram took are the first recorded, as it refuses every send after the first it refuses.
func (p *platform) Buttons(n int) []string {
	p.t.Helper()
	markups := make([]telego.InlineKeyboardMarkup, 0, p.Posted())
	for _, c := range p.recorder.Calls() {
		var body struct {
			MessageID   int                         `json:"message_id"`
			ReplyMarkup telego.InlineKeyboardMarkup `json:"reply_markup"`
		}
		if err := json.Unmarshal([]byte(p.encoded(c.body)), &body); err != nil {
			p.t.Fatalf("json.Unmarshal(%v) = %v; want nil", c.body, err)
		}
		switch {
		case c.method == "sendRichMessage" && len(markups) < cap(markups):
			markups = append(markups, body.ReplyMarkup)
		case c.method == "editMessageReplyMarkup":
			markups[body.MessageID-101] = body.ReplyMarkup
		}
	}
	var labels []string
	for _, row := range markups[n].InlineKeyboard {
		for _, button := range row {
			labels = append(labels, button.Text)
		}
	}
	return labels
}
