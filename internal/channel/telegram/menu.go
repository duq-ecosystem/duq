package telegram

import (
	"context"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

var _ channel.Menu = (*Channel)(nil)

// SetMenu makes commands the bot's commands in the default scope and for every language (setMyCommands), where the
// bot's menu of a chat reads them when no narrower scope has a list; no command deletes that list (deleteMyCommands),
// as setMyCommands is documented for a list of commands only.
func (c *Channel) SetMenu(ctx context.Context, commands []channel.Command) error {
	if len(commands) == 0 {
		return c.bot.DeleteMyCommands(ctx, nil)
	}
	list := make([]telego.BotCommand, 0, len(commands))
	for _, command := range commands {
		list = append(list, telego.BotCommand{Command: command.Name, Description: command.Description})
	}
	return c.bot.SetMyCommands(ctx, &telego.SetMyCommandsParams{Commands: list})
}
