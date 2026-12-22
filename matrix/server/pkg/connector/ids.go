package connector

import (
	"strings"

	"maunium.net/go/mautrix/bridgev2/networkid"
)

const selfUserID = networkid.UserID(":self")

func makePortalKey(agentID string, sessionID string, receiver networkid.UserLoginID) networkid.PortalKey {
	return networkid.PortalKey{ID: networkid.PortalID(agentID + ":" + sessionID), Receiver: receiver}
}

func portalSessionID(portalID networkid.PortalID) string {
	_, sessionID, _ := strings.Cut(string(portalID), ":")
	return sessionID
}
