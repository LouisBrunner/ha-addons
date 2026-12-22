package main

import (
	"maunium.net/go/mautrix/bridgev2/matrix/mxmain"

	"github.com/LouisBrunner/ha-addons/matrix/server/pkg/connector"
)

var (
	Tag       = "unknown"
	Commit    = "unknown"
	BuildTime = "unknown"
)

func main() {
	m := mxmain.BridgeMain{
		Name:        "acp-bridge",
		Description: "A Matrix-ACP bridge",
		URL:         "https://github.com/LouisBrunner/ha-addons",
		Version:     "0.1.0",
		Connector:   &connector.Connector{},
	}
	m.InitVersion(Tag, Commit, BuildTime)
	m.Run()
}
