package connector

import (
	"context"
	"strings"

	"github.com/coder/acp-go-sdk"
	"maunium.net/go/mautrix/bridgev2"
	"maunium.net/go/mautrix/bridgev2/networkid"
)

func (me *Client) resolve(ctx context.Context) (*bridgev2.ResolveIdentifierResponse, error) {
	userID := networkid.UserID(me.agent.ID)
	ghost, err := me.main.Bridge.GetGhostByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &bridgev2.ResolveIdentifierResponse{Ghost: ghost, UserID: userID, UserInfo: me.userInfo()}, nil
}

func (me *Client) ResolveIdentifier(ctx context.Context, identifier string, createChat bool) (*bridgev2.ResolveIdentifierResponse, error) {
	if strings.ToLower(strings.TrimSpace(identifier)) != me.agent.ID {
		return nil, bridgev2.ErrResolveIdentifierTryNext
	}
	resp, err := me.resolve(ctx)
	if err != nil {
		return nil, err
	}
	if createChat {
		resp.Chat, err = me.createChat(ctx)
	}
	return resp, err
}

func (me *Client) CreateChatWithGhost(ctx context.Context, ghost *bridgev2.Ghost) (*bridgev2.CreateChatResponse, error) {
	if string(ghost.ID) != me.agent.ID {
		return nil, bridgev2.ErrResolveIdentifierTryNext
	}
	return me.createChat(ctx)
}

func (me *Client) GetContactList(ctx context.Context) ([]*bridgev2.ResolveIdentifierResponse, error) {
	resp, err := me.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return []*bridgev2.ResolveIdentifierResponse{resp}, nil
}

func (me *Client) createChat(ctx context.Context) (*bridgev2.CreateChatResponse, error) {
	sess, err := me.link.newSession(ctx, func(id acp.SessionId) networkid.PortalKey {
		return makePortalKey(me.agent.ID, string(id), me.login.ID)
	})
	if err != nil {
		return nil, err
	}
	info, err := me.GetChatInfo(ctx, nil)
	if err != nil {
		return nil, err
	}
	info.ExtraUpdates = func(ctx context.Context, portal *bridgev2.Portal) bool {
		meta := portal.Metadata.(*PortalMetadata)
		changed := meta.SessionID != string(sess.id)
		meta.SessionID = string(sess.id)
		return changed
	}
	return &bridgev2.CreateChatResponse{PortalKey: sess.key, PortalInfo: info}, nil
}
