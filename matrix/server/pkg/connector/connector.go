package connector

import (
	"context"

	"maunium.net/go/mautrix/bridgev2"
	"maunium.net/go/mautrix/bridgev2/commands"
	"maunium.net/go/mautrix/bridgev2/database"
	"maunium.net/go/mautrix/bridgev2/networkid"
)

type Connector struct {
	Bridge *bridgev2.Bridge
	Config Config
}

var (
	_ bridgev2.NetworkConnector            = (*Connector)(nil)
	_ bridgev2.ConfigValidatingNetwork     = (*Connector)(nil)
	_ bridgev2.IdentifierValidatingNetwork = (*Connector)(nil)
)

func (me *Connector) Init(bridge *bridgev2.Bridge) {
	me.Bridge = bridge
	bridge.Commands.(*commands.Processor).AddHandlers(cmdCancel)
}

func (me *Connector) Start(ctx context.Context) error {
	return nil
}

func (me *Connector) GetName() bridgev2.BridgeName {
	return bridgev2.BridgeName{
		DisplayName:          "ACP",
		NetworkURL:           "https://agentclientprotocol.com",
		NetworkID:            "acp",
		BeeperBridgeType:     "github.com/LouisBrunner/ha-addons/matrix/server",
		DefaultPort:          29399,
		DefaultCommandPrefix: "!acp",
	}
}

func (me *Connector) GetDBMetaTypes() database.MetaTypes {
	return database.MetaTypes{
		Portal: func() any {
			return &PortalMetadata{}
		},
	}
}

func (me *Connector) GetBridgeInfoVersion() (info, capabilities int) {
	return 1, 1
}

func (me *Connector) ValidateUserID(id networkid.UserID) bool {
	return me.Config.agent(string(id)) != nil
}
