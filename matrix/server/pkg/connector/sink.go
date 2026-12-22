package connector

import (
	"context"
	"errors"

	"maunium.net/go/mautrix/bridgev2"
	"maunium.net/go/mautrix/bridgev2/database"
	"maunium.net/go/mautrix/bridgev2/networkid"
	"maunium.net/go/mautrix/bridgev2/simplevent"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/format"
)

type bridgeSink struct {
	login   *bridgev2.UserLogin
	agentID string
	key     networkid.PortalKey
}

var _ roomSink = (*bridgeSink)(nil)

func (me *bridgeSink) meta(evtType bridgev2.RemoteEventType) simplevent.EventMeta {
	return simplevent.EventMeta{
		Type:      evtType,
		PortalKey: me.key,
		Sender:    bridgev2.EventSender{Sender: networkid.UserID(me.agentID)},
	}
}

func (me *bridgeSink) Send(id networkid.MessageID, msgType event.MessageType, text string) {
	me.login.QueueRemoteEvent(&simplevent.Message[string]{
		EventMeta: me.meta(bridgev2.RemoteEventMessage),
		Data:      text,
		ID:        id,
		ConvertMessageFunc: func(ctx context.Context, portal *bridgev2.Portal, intent bridgev2.MatrixAPI, data string) (*bridgev2.ConvertedMessage, error) {
			return &bridgev2.ConvertedMessage{Parts: []*bridgev2.ConvertedMessagePart{{
				Type:    event.EventMessage,
				Content: renderContent(msgType, data),
			}}}, nil
		},
	})
}

func (me *bridgeSink) Edit(id networkid.MessageID, msgType event.MessageType, text string) {
	me.login.QueueRemoteEvent(&simplevent.Message[string]{
		EventMeta:     me.meta(bridgev2.RemoteEventEdit),
		Data:          text,
		TargetMessage: id,
		ConvertEditFunc: func(ctx context.Context, portal *bridgev2.Portal, intent bridgev2.MatrixAPI, existing []*database.Message, data string) (*bridgev2.ConvertedEdit, error) {
			if len(existing) == 0 {
				return nil, errors.New("edited message not found")
			}
			return &bridgev2.ConvertedEdit{ModifiedParts: []*bridgev2.ConvertedEditPart{{
				Part:    existing[0],
				Type:    event.EventMessage,
				Content: renderContent(msgType, data),
			}}}, nil
		},
	})
}

func renderContent(msgType event.MessageType, text string) *event.MessageEventContent {
	if msgType != event.MsgText {
		return &event.MessageEventContent{MsgType: msgType, Body: text}
	}
	content := format.RenderMarkdown(text, true, false)
	content.MsgType = msgType
	return &content
}
