package connector

import (
	"fmt"

	"github.com/coder/acp-go-sdk"
)

func (me *session) startTurn(blocks []acp.ContentBlock) error {
	me.mu.Lock()
	defer me.mu.Unlock()
	if me.running {
		return errTurnRunning
	}
	live, err := me.link.current()
	if err != nil {
		return err
	}
	me.running = true
	clear(me.tools)
	go me.runTurn(live.conn, blocks)
	return nil
}

func (me *session) runTurn(conn *acp.ClientSideConnection, blocks []acp.ContentBlock) {
	resp, err := conn.Prompt(me.link.ctx, acp.PromptRequest{SessionId: me.id, Prompt: blocks})
	me.mu.Lock()
	defer me.mu.Unlock()
	me.closeTextLocked()
	me.running = false
	if err != nil {
		me.noticeLocked(fmt.Sprintf("Prompt failed: %v", err))
		return
	}
	text := stopReasonNotice(resp.StopReason)
	if text != "" {
		me.noticeLocked(text)
	}
}

func stopReasonNotice(reason acp.StopReason) string {
	switch reason {
	case acp.StopReasonMaxTokens:
		return "The agent stopped: token limit reached."
	case acp.StopReasonMaxTurnRequests:
		return "The agent stopped: request limit for this turn reached."
	case acp.StopReasonRefusal:
		return "The agent refused to continue."
	case acp.StopReasonCancelled:
		return "Cancelled."
	default:
		return ""
	}
}

func (me *session) cancel() (wasRunning bool, err error) {
	me.mu.Lock()
	wasRunning = me.running
	me.mu.Unlock()
	me.resolvePermission(-1)
	live, err := me.link.current()
	if err != nil {
		return wasRunning, err
	}
	return wasRunning, live.conn.Cancel(me.link.ctx, acp.CancelNotification{SessionId: me.id})
}
