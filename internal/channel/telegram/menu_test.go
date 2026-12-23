package telegram

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// Pipeline: The bot's commands are set for every chat and every language.
func TestPipelineTheBotsCommandsAreSetForEveryChatAndEveryLanguage(t *testing.T) {
	t.Parallel()
	c, r := recording(t, func(string) (int, string) { return http.StatusOK, acknowledged })
	var shown channel.Channel = c
	menu, ok := shown.(channel.Menu)
	if !ok {
		t.Fatalf("the channel %T offers no menu of commands; want channel.Menu", c)
	}
	commands := []channel.Command{{Name: "engine", Description: "Show the engine"}, {Name: "key", Description: "Give a key"}}
	if err := menu.SetMenu(t.Context(), commands); err != nil {
		t.Fatalf("SetMenu(%+v) = %v; want nil", commands, err)
	}
	if err := menu.SetMenu(t.Context(), nil); err != nil {
		t.Fatalf("SetMenu of no command = %v; want nil", err)
	}
	set := map[string]any{"commands": []any{
		map[string]any{"command": "engine", "description": "Show the engine"},
		map[string]any{"command": "key", "description": "Give a key"},
	}}
	calls := r.Calls()
	if len(calls) != 2 || calls[0].method != "setMyCommands" || !reflect.DeepEqual(calls[0].body, set) ||
		calls[1].method != "deleteMyCommands" || len(calls[1].body) != 0 {
		t.Errorf("Telegram was called %+v; want setMyCommands with %v and no scope and no language, then deleteMyCommands with neither", calls, set)
	}
}

// Pipeline: Commands Telegram refuses are an error of the menu.
func TestPipelineCommandsTelegramRefusesAreAnErrorOfTheMenu(t *testing.T) {
	t.Parallel()
	const refusal = "Bad Request: BOT_COMMAND_INVALID"
	c, _ := recording(t, func(string) (int, string) {
		return http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"` + refusal + `"}`
	})
	err := c.SetMenu(t.Context(), []channel.Command{{Name: "Engine", Description: "Show the engine"}})
	if err == nil || !strings.Contains(err.Error(), "setMyCommands") || !strings.Contains(err.Error(), refusal) {
		t.Errorf("SetMenu of a command Telegram refuses = %v; want an error that names setMyCommands and holds %q", err, refusal)
	}
}
