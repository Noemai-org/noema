// Command mcpfacade is the stateless MCP facade of BEN-39 M2 (red stub: nothing is built yet).
package main

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"time"
)

const (
	EnvListenAddr      = "NOEMA_MCP_LISTEN_ADDR"
	EnvCoreBaseURL     = "NOEMA_MCP_CORE_BASE_URL"
	EnvCallTimeoutMS   = "NOEMA_MCP_CALL_TIMEOUT_MS"
	EnvReadTimeoutMS   = "NOEMA_MCP_READ_TIMEOUT_MS"
	EnvMaxBodyBytes    = "NOEMA_MCP_MAX_BODY_BYTES"
	EnvMaxReplyBytes   = "NOEMA_MCP_MAX_REPLY_BYTES"
	EnvProtocolVersion = "NOEMA_MCP_PROTOCOL_VERSION"
)

const (
	proposeTool     = "propose_action"
	statusTool      = "get_proposal_status"
	signatureHeader = "Noema-Agent-Signature"
)

type settings struct {
	listen          string
	base            *url.URL
	callTimeout     time.Duration
	readTimeout     time.Duration
	maxBody         int64
	maxReply        int64
	protocolVersion string
}

func loadSettings(getenv func(string) string) (settings, error) {
	return settings{}, errors.New("mcpfacade: not built")
}

func newClient() *http.Client { return &http.Client{} }

func newHandler(s settings, client *http.Client) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNotImplemented) })
}

var proposalIDPattern = ""

func main() { os.Exit(2) }
