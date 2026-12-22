package connector

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/coder/acp-go-sdk"
	"go.mau.fi/util/random"
	"maunium.net/go/mautrix/bridgev2/networkid"
	"maunium.net/go/mautrix/event"
)

const (
	messageIDSuffixLength = 12
	resetNotice           = "The agent could not restore the previous session, so the conversation history was reset."
)

var errTurnRunning = errors.New("the agent is still working on the previous message or waiting for a permission answer (reply with an option number)")

type roomSink interface {
	Send(id networkid.MessageID, msgType event.MessageType, text string)
	Edit(id networkid.MessageID, msgType event.MessageType, text string)
}

type streamedText struct {
	id       networkid.MessageID
	full     string
	sent     string
	lastEdit time.Time
}

type toolNotice struct {
	id     networkid.MessageID
	title  string
	status acp.ToolCallStatus
}

type session struct {
	link *agentLink
	key  networkid.PortalKey
	id   acp.SessionId
	gen  int
	sink roomSink

	mu      sync.Mutex
	loading bool
	running bool
	text    *streamedText
	timer   *time.Timer
	tools   map[acp.ToolCallId]*toolNotice
	perm    *pendingPermission
}

func newSession(link *agentLink, key networkid.PortalKey, id acp.SessionId, gen int) *session {
	return &session{
		link:  link,
		key:   key,
		id:    id,
		gen:   gen,
		sink:  link.newSink(key),
		tools: map[acp.ToolCallId]*toolNotice{},
	}
}

func (me *session) newMessageID() networkid.MessageID {
	return networkid.MessageID(fmt.Sprintf("%s:%s", me.id, random.String(messageIDSuffixLength)))
}

func (me *session) setLoading(loading bool) {
	me.mu.Lock()
	defer me.mu.Unlock()
	me.loading = loading
}

func (me *session) notice(text string) {
	me.mu.Lock()
	defer me.mu.Unlock()
	me.noticeLocked(text)
}

func (me *session) noticeLocked(text string) {
	me.sink.Send(me.newMessageID(), event.MsgNotice, text)
}

func (me *session) handleUpdate(update acp.SessionUpdate) {
	me.mu.Lock()
	defer me.mu.Unlock()
	if me.loading {
		return
	}
	switch {
	case update.AgentMessageChunk != nil:
		if update.AgentMessageChunk.Content.Text != nil {
			me.appendTextLocked(update.AgentMessageChunk.Content.Text.Text)
		}
	case update.ToolCall != nil:
		me.startToolLocked(update.ToolCall)
	case update.ToolCallUpdate != nil:
		me.updateToolLocked(update.ToolCallUpdate)
	default:
		me.link.log.Debug().Str("session_id", string(me.id)).Msg("Ignoring session update")
	}
}

func (me *session) appendTextLocked(chunk string) {
	if me.text == nil {
		if strings.TrimSpace(chunk) == "" {
			return
		}
		me.text = &streamedText{id: me.newMessageID(), full: chunk, sent: chunk, lastEdit: time.Now()}
		me.sink.Send(me.text.id, event.MsgText, chunk)
		return
	}
	me.text.full += chunk
	wait := me.link.editInterval - time.Since(me.text.lastEdit)
	if wait <= 0 {
		me.flushLocked()
	} else if me.timer == nil {
		me.timer = time.AfterFunc(wait, me.flushOnTimer)
	}
}

func (me *session) flushOnTimer() {
	me.mu.Lock()
	defer me.mu.Unlock()
	me.timer = nil
	if me.text != nil {
		me.flushLocked()
	}
}

func (me *session) flushLocked() {
	if me.timer != nil {
		me.timer.Stop()
		me.timer = nil
	}
	if me.text.full != me.text.sent {
		me.sink.Edit(me.text.id, event.MsgText, me.text.full)
		me.text.sent = me.text.full
	}
	me.text.lastEdit = time.Now()
}

func (me *session) closeTextLocked() {
	if me.text == nil {
		return
	}
	me.flushLocked()
	me.text = nil
}

func (me *toolNotice) render() string {
	status := me.status
	if status == "" {
		status = acp.ToolCallStatusPending
	}
	return fmt.Sprintf("Tool: %s (%s)", me.title, status)
}

func (me *session) startToolLocked(call *acp.SessionUpdateToolCall) {
	me.closeTextLocked()
	tool := &toolNotice{id: me.newMessageID(), title: call.Title, status: call.Status}
	me.tools[call.ToolCallId] = tool
	me.sink.Send(tool.id, event.MsgNotice, tool.render())
}

func (me *session) updateToolLocked(update *acp.SessionToolCallUpdate) {
	tool := me.tools[update.ToolCallId]
	if tool == nil {
		return
	}
	changed := false
	if update.Title != nil && *update.Title != tool.title {
		tool.title = *update.Title
		changed = true
	}
	if update.Status != nil && *update.Status != tool.status {
		tool.status = *update.Status
		changed = true
	}
	if changed {
		me.sink.Edit(tool.id, event.MsgNotice, tool.render())
	}
}
