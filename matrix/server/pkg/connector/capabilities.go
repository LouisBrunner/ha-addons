package connector

import (
	"context"

	"maunium.net/go/mautrix/bridgev2"
	"maunium.net/go/mautrix/event"
)

var genCaps = &bridgev2.NetworkGeneralCapabilities{
	Provisioning: bridgev2.ProvisioningCapabilities{
		ResolveIdentifier: bridgev2.ResolveIdentifierCapabilities{
			CreateDM:       true,
			LookupUsername: true,
			ContactList:    true,
		},
	},
}

var textCaps = &event.RoomFeatures{
	ID: "fi.mau.acp.capabilities.text.2026_10_22",
}

var imageCaps = &event.RoomFeatures{
	ID: "fi.mau.acp.capabilities.image.2026_10_22",
	File: map[event.CapabilityMsgType]*event.FileFeatures{
		event.MsgImage: {
			MimeTypes: map[string]event.CapabilitySupportLevel{
				"image/png":  event.CapLevelFullySupported,
				"image/jpeg": event.CapLevelFullySupported,
				"image/gif":  event.CapLevelFullySupported,
				"image/webp": event.CapLevelFullySupported,
			},
			Caption: event.CapLevelFullySupported,
		},
	},
}

func (me *Connector) GetCapabilities() *bridgev2.NetworkGeneralCapabilities {
	return genCaps
}

func (me *Client) GetCapabilities(ctx context.Context, portal *bridgev2.Portal) *event.RoomFeatures {
	live, err := me.link.current()
	if err == nil && live.caps.PromptCapabilities.Image {
		return imageCaps
	}
	return textCaps
}
