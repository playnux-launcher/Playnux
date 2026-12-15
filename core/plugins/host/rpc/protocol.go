// Package rpc is the experimental out-of-process plugin protocol (P11).
//
// It is a minimal versioned JSON-lines RPC over stdin/stdout. The host starts
// the plugin binary and validates protocol version, plugin identity, and the
// plugin's declared capabilities against an allowlist. The prototype currently
// exposes only handshake, ping, and shutdown; it does not dispatch store APIs.
// It is NOT an OS sandbox: a child process running as the same user can still
// read the user's files, open sockets, and spawn children unless the OS adds
// isolation (namespaces, container, seccomp, job objects, App Sandbox).
package rpc

import (
	"encoding/json"
	"fmt"
)

// ProtocolVersion is the only protocol version accepted by this prototype.
const ProtocolVersion = 1

// DefaultMaxMessageBytes bounds one JSON line from either side.
const DefaultMaxMessageBytes = 1 << 20

// Request is one host-to-plugin call.
type Request struct {
	ID     uint64          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// Response is one plugin-to-host reply. Exactly one of Result or Error is set.
type Response struct {
	ID     uint64          `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *RPCError       `json:"error,omitempty"`
}

// RPCError is a structured error returned by the plugin.
type RPCError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *RPCError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Code == "" {
		return e.Message
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// HandshakeParams is sent by the host as the first request.
type HandshakeParams struct {
	ProtocolVersion int      `json:"protocolVersion"`
	HostVersion     string   `json:"hostVersion,omitempty"`
	Capabilities    []string `json:"capabilities,omitempty"`
}

// HandshakeResult is returned by the plugin. Capabilities is the subset the
// plugin declares it needs; the host rejects anything outside its allowlist.
type HandshakeResult struct {
	ProtocolVersion int      `json:"protocolVersion"`
	PluginID        string   `json:"pluginId"`
	Version         string   `json:"version"`
	Capabilities    []string `json:"capabilities,omitempty"`
}

// MethodHandshake, MethodPing, and MethodShutdown are the only methods in the
// prototype. Store/metadata operations will be added one capability at a time.
const (
	MethodHandshake = "handshake"
	MethodPing      = "ping"
	MethodShutdown  = "shutdown"
)
