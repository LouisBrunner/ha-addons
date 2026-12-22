package connector

import (
	"maunium.net/go/mautrix/bridgev2/commands"
)

var cmdCancel = &commands.FullHandler{
	Func: func(ce *commands.Event) {
		login := ce.Bridge.GetCachedUserLoginByID(ce.Portal.Receiver)
		if login == nil {
			ce.Reply("You are not logged in to this agent")
			return
		}
		client, ok := login.Client.(*Client)
		if !ok || client.link == nil {
			ce.Reply("This agent is not available")
			return
		}
		sess := client.link.existingSession(ce.Portal.PortalKey)
		if sess == nil {
			ce.Reply("Nothing to cancel")
			return
		}
		wasRunning, err := sess.cancel()
		if err != nil {
			ce.Log.Err(err).Msg("Failed to cancel session")
			ce.Reply("Failed to cancel: %v", err)
		} else if !wasRunning {
			ce.Reply("Nothing to cancel")
		}
	},
	Name: "cancel",
	Help: commands.HelpMeta{
		Section:     commands.HelpSectionGeneral,
		Description: "Cancel what the agent is currently doing in this chat",
	},
	RequiresPortal: true,
}
