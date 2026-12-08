// Package mieru runs a mieru server inside F-UI's sing-box core.
//
// The inbound follows hiddify-sing-box's mieru inbound (GPL-3.0), which is
// what the Hiddify client is tested against, and uses the official mieru
// library (github.com/enfein/mieru, GPL-3.0) for the protocol itself.
package mieru

import (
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
