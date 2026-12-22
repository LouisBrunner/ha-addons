package connector

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/coder/acp-go-sdk"
	"go.mau.fi/util/random"
	"maunium.net/go/mautrix/bridgev2"
	"maunium.net/go/mautrix/bridgev2/database"
	"maunium.net/go/mautrix/bridgev2/networkid"
	"maunium.net/go/mautrix/event"
)

const sentMessageIDLength = 16

var (
	errImagesUnsupported = errors.New("this agent does not accept images, the image was not forwarded")
	errUnsupportedType   = errors.New("only text and image messages can be forwarded to the agent")
)

func rejectMessage(err error) error {
	return bridgev2.WrapErrorInStatus(err).
		WithIsCertain(true).
		WithStatus(event.MessageStatusFail).
		WithErrorReason(event.MessageStatusUnsupported).
		WithErrorAsMessage()
}

func (me *Client) HandleMatrixMessage(ctx context.Context, msg *bridgev2.MatrixMessage) (*bridgev2.MatrixMessageResponse, error) {
	if me.link == nil {
		return nil, rejectMessage(errNotConnected)
	}
	meta := msg.Portal.Metadata.(*PortalMetadata)
	sessionID := meta.SessionID
	if sessionID == "" {
		sessionID = portalSessionID(msg.Portal.ID)
	}
	sess, err := me.link.openSession(ctx, msg.Portal.PortalKey, sessionID)
	if err != nil {
		return nil, rejectMessage(err)
	}
	if string(sess.id) != meta.SessionID {
		meta.SessionID = string(sess.id)
		err = msg.Portal.Save(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to save session ID: %w", err)
		}
	}
	if msg.Content.MsgType == event.MsgText && sess.answerPermission(msg.Content.Body) {
		return sentResponse(), nil
	}
	blocks, err := me.promptBlocks(ctx, msg.Content)
	if err != nil {
		return nil, rejectMessage(err)
	}
	err = sess.startTurn(blocks)
	if err != nil {
		return nil, rejectMessage(err)
	}
	return sentResponse(), nil
}

func sentResponse() *bridgev2.MatrixMessageResponse {
	return &bridgev2.MatrixMessageResponse{DB: &database.Message{
		ID:        networkid.MessageID(random.String(sentMessageIDLength)),
		SenderID:  selfUserID,
		Timestamp: time.Now(),
	}}
}

func (me *Client) promptBlocks(ctx context.Context, content *event.MessageEventContent) ([]acp.ContentBlock, error) {
	switch content.MsgType {
	case event.MsgText:
		return []acp.ContentBlock{acp.TextBlock(content.Body)}, nil
	case event.MsgImage:
		return me.imageBlocks(ctx, content)
	default:
		return nil, errUnsupportedType
	}
}

func (me *Client) imageBlocks(ctx context.Context, content *event.MessageEventContent) ([]acp.ContentBlock, error) {
	live, err := me.link.current()
	if err != nil {
		return nil, err
	}
	if !live.caps.PromptCapabilities.Image {
		return nil, errImagesUnsupported
	}
	data, err := me.main.Bridge.Bot.DownloadMedia(ctx, content.URL, content.File)
	if err != nil {
		return nil, fmt.Errorf("failed to download the image: %w", err)
	}
	mimeType := http.DetectContentType(data)
	if content.Info != nil && content.Info.MimeType != "" {
		mimeType = content.Info.MimeType
	}
	var blocks []acp.ContentBlock
	if content.FileName != "" && content.FileName != content.Body {
		blocks = append(blocks, acp.TextBlock(content.Body))
	}
	return append(blocks, acp.ImageBlock(base64.StdEncoding.EncodeToString(data), mimeType)), nil
}
