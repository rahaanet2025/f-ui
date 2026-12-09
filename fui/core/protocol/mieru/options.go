// Package mieru runs a mieru server inside F-UI's sing-box core.
//
// The inbound follows hiddify-sing-box's mieru inbound (GPL-3.0), which is
// what the Hiddify client is tested against, and uses the official mieru
// library (github.com/enfein/mieru, GPL-3.0) for the protocol itself.
package mieru

import (
	"encoding/json"

	"github.com/sagernet/sing-box/option"
)

const TypeMieru = "mieru"

// InboundOptions is the panel's shape of a mieru inbound. listen_port with
// protocol (TCP or UDP) is the simple form the panel edits; portBindings is the full form
// mieru itself uses and wins when it is set.
type InboundOptions struct {
	option.ListenOptions
	Users        []User        `json:"users,omitempty"`
	Protocol     string        `json:"protocol,omitempty"`
	PortRange    string        `json:"port_range,omitempty"`
	PortBindings []PortBinding `json:"portBindings,omitempty"`
	Multiplexing string        `json:"multiplexing,omitempty"`
	// TrafficPattern is mieru's own trafficPattern object, in mieru's field
	// names and enum strings (docs/traffic-pattern.md), so every option of
	// the installed mieru works without F-UI knowing it. The server uses it
	// for what it sends; links carry it so mieru clients use it too.
	TrafficPattern json.RawMessage `json:"trafficPattern,omitempty"`
}

type PortBinding struct {
	Protocol  string `json:"protocol,omitempty"`
	PortRange string `json:"portRange,omitempty"`
	Port      uint16 `json:"port,omitempty"`
}

// User is one client. The name is the F-UI client name, so traffic is
// counted against the right client.
type User struct {
	Name     string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}
