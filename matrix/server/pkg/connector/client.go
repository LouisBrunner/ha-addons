package connector

import (
	"context"

	"go.mau.fi/util/ptr"
	"maunium.net/go/mautrix/bridgev2"
	"maunium.net/go/mautrix/bridgev2/database"
	"maunium.net/go/mautrix/bridgev2/networkid"
	"maunium.net/go/mautrix/bridgev2/status"
)

type Client struct {
	main  *Connector
	login *bridgev2.UserLogin
	agent *AgentConfig
	link  *agentLink
}

var (
	_ bridgev2.NetworkAPI                    = (*Client)(nil)
	_ bridgev2.IdentifierResolvingNetworkAPI = (*Client)(nil)
	_ bridgev2.GhostDMCreatingNetworkAPI     = (*Client)(nil)
	_ bridgev2.ContactListingNetworkAPI      = (*Client)(nil)
)

func init() {
	status.BridgeStateHumanErrors.Update(status.BridgeStateErrorMap{
		"acp-unknown-agent":   "This agent was removed from the bridge config",
		"acp-bad-credentials": "The agent rejected the configured credentials",
		"acp-connect-fail":    "Failed to connect to the agent, trying to reconnect...",
		"acp-disconnected":    "Disconnected from the agent, trying to reconnect...",
	})
}

func (me *Connector) LoadUserLogin(ctx context.Context, login *bridgev2.UserLogin) error {
	client := &Client{main: me, login: login, agent: me.Config.agent(string(login.ID))}
	if client.agent != nil {
		client.link = newAgentLink(client.agent, &me.Config, login.Log.With().Str("component", "acp").Logger(), client.newSink, login.BridgeState.Send)
	}
	login.Client = client
	return nil
}

func (me *Client) newSink(key networkid.PortalKey) roomSink {
	return &bridgeSink{login: me.login, agentID: me.agent.ID, key: key}
}

func (me *Client) Connect(ctx context.Context) {
	if me.link == nil {
		me.login.BridgeState.Send(status.BridgeState{StateEvent: status.StateBadCredentials, Error: "acp-unknown-agent"})
		return
	}
	me.login.BridgeState.Send(status.BridgeState{StateEvent: status.StateConnecting})
	me.link.start(me.main.Bridge.BackgroundCtx)
}

func (me *Client) Disconnect() {
	if me.link != nil {
		me.link.stop()
	}
}

func (me *Client) IsLoggedIn() bool {
	return me.link != nil && me.link.connected()
}

func (me *Client) LogoutRemote(ctx context.Context) {
	me.Disconnect()
}

func (me *Client) IsThisUser(ctx context.Context, userID networkid.UserID) bool {
	return userID == selfUserID
}

func (me *Client) GetChatInfo(ctx context.Context, portal *bridgev2.Portal) (*bridgev2.ChatInfo, error) {
	members := bridgev2.ChatMemberMap{}
	members.Add(bridgev2.ChatMember{EventSender: bridgev2.EventSender{IsFromMe: true, Sender: selfUserID}})
	members.Add(bridgev2.ChatMember{EventSender: bridgev2.EventSender{Sender: networkid.UserID(me.agent.ID)}})
	return &bridgev2.ChatInfo{
		Type: ptr.Ptr(database.RoomTypeDM),
		Members: &bridgev2.ChatMemberList{
			IsFull:           true,
			TotalMemberCount: len(members),
			OtherUserID:      networkid.UserID(me.agent.ID),
			MemberMap:        members,
		},
	}, nil
}

func (me *Client) userInfo() *bridgev2.UserInfo {
	return &bridgev2.UserInfo{Name: ptr.Ptr(me.agent.Name), IsBot: ptr.Ptr(true)}
}

func (me *Client) GetUserInfo(ctx context.Context, ghost *bridgev2.Ghost) (*bridgev2.UserInfo, error) {
	return me.userInfo(), nil
}
