package connector

import (
	"context"
	"strconv"
	"strings"
	"text/template"
	"time"

	"github.com/coder/acp-go-sdk"
	"maunium.net/go/mautrix/event"
)

const cancelledChoice = -1

var permissionTemplate = template.Must(template.New("permission").Parse(`Permission requested: {{.Title}}

{{range .Options}}{{.}}
{{end}}
Reply with a number to choose.`))

type pendingPermission struct {
	options []acp.PermissionOption
	choice  chan int
}

type permissionView struct {
	Title   string
	Options []string
}

func renderPermission(req acp.RequestPermissionRequest) (string, error) {
	view := permissionView{}
	if req.ToolCall.Title != nil {
		view.Title = *req.ToolCall.Title
	}
	for i, option := range req.Options {
		view.Options = append(view.Options, strconv.Itoa(i+1)+". "+option.Name)
	}
	var out strings.Builder
	err := permissionTemplate.Execute(&out, view)
	return out.String(), err
}

func (me *session) requestPermission(ctx context.Context, req acp.RequestPermissionRequest) acp.RequestPermissionOutcome {
	cancelled := acp.NewRequestPermissionOutcomeCancelled()
	text, err := renderPermission(req)
	if err != nil {
		me.link.log.Err(err).Msg("Failed to render permission request")
		return cancelled
	}
	pending := &pendingPermission{options: req.Options, choice: make(chan int, 1)}
	me.mu.Lock()
	if me.perm != nil {
		me.mu.Unlock()
		return cancelled
	}
	me.closeTextLocked()
	me.perm = pending
	me.sink.Send(me.newMessageID(), event.MsgText, text)
	me.mu.Unlock()

	timer := time.NewTimer(me.link.permissionTimeout)
	defer timer.Stop()
	outcome := cancelled
	select {
	case choice := <-pending.choice:
		if choice != cancelledChoice {
			outcome = acp.NewRequestPermissionOutcomeSelected(req.Options[choice].OptionId)
		}
	case <-timer.C:
		me.notice("The permission request timed out and was cancelled.")
	case <-ctx.Done():
	}
	me.mu.Lock()
	defer me.mu.Unlock()
	if me.perm == pending {
		me.perm = nil
	}
	return outcome
}

func (me *session) resolvePermission(choice int) bool {
	me.mu.Lock()
	defer me.mu.Unlock()
	if me.perm == nil || (choice != cancelledChoice && choice >= len(me.perm.options)) {
		return false
	}
	me.perm.choice <- choice
	me.perm = nil
	return true
}

func (me *session) answerPermission(text string) bool {
	number, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || number < 1 {
		return false
	}
	return me.resolvePermission(number - 1)
}
