package connector

import (
	"context"
	"errors"
	"fmt"

	"maunium.net/go/mautrix/bridgev2"
	"maunium.net/go/mautrix/bridgev2/database"
	"maunium.net/go/mautrix/bridgev2/networkid"
	"maunium.net/go/mautrix/bridgev2/status"
)

const loginFlowID = "agent"

var loginFlows = []bridgev2.LoginFlow{{
	Name:        "Agent",
	Description: "Connect to one of the ACP agents configured in the bridge",
	ID:          loginFlowID,
}}

func (me *Connector) GetLoginFlows() []bridgev2.LoginFlow {
	return loginFlows
}

func (me *Connector) CreateLogin(ctx context.Context, user *bridgev2.User, flowID string) (bridgev2.LoginProcess, error) {
	if flowID != loginFlowID {
		return nil, fmt.Errorf("unknown flow ID: %s", flowID)
	}
	return &agentLogin{user: user, main: me}, nil
}

type agentLogin struct {
	user *bridgev2.User
	main *Connector
}

var _ bridgev2.LoginProcessUserInput = (*agentLogin)(nil)

func (me *agentLogin) Start(ctx context.Context) (*bridgev2.LoginStep, error) {
	agents := me.main.Config.Agents
	switch len(agents) {
	case 0:
		return nil, errors.New("no agents are configured in the bridge")
	case 1:
		return me.finish(ctx, &agents[0])
	}
	ids := make([]string, len(agents))
	for i, agent := range agents {
		ids[i] = agent.ID
	}
	return &bridgev2.LoginStep{
		Type:   bridgev2.LoginStepTypeUserInput,
		StepID: "fi.mau.acp.agent",
		UserInputParams: &bridgev2.LoginUserInputParams{
			Fields: []bridgev2.LoginInputDataField{{
				Type:    bridgev2.LoginInputFieldTypeSelect,
				ID:      "agent",
				Name:    "Agent",
				Options: ids,
			}},
		},
	}, nil
}

func (me *agentLogin) Cancel() {}

func (me *agentLogin) SubmitUserInput(ctx context.Context, input map[string]string) (*bridgev2.LoginStep, error) {
	agent := me.main.Config.agent(input["agent"])
	if agent == nil {
		return nil, fmt.Errorf("unknown agent %q", input["agent"])
	}
	return me.finish(ctx, agent)
}

func (me *agentLogin) finish(ctx context.Context, agent *AgentConfig) (*bridgev2.LoginStep, error) {
	login, err := me.user.NewLogin(ctx, &database.UserLogin{
		ID:            networkid.UserLoginID(agent.ID),
		RemoteName:    agent.Name,
		RemoteProfile: status.RemoteProfile{Name: agent.Name},
	}, &bridgev2.NewLoginParams{})
	if err != nil {
		return nil, err
	}
	go login.Client.Connect(login.Log.WithContext(me.main.Bridge.BackgroundCtx))
	return &bridgev2.LoginStep{
		Type:         bridgev2.LoginStepTypeComplete,
		StepID:       "fi.mau.acp.complete",
		Instructions: fmt.Sprintf("Connecting to %s", agent.Name),
		CompleteParams: &bridgev2.LoginCompleteParams{
			UserLoginID: login.ID,
			UserLogin:   login,
		},
	}, nil
}
