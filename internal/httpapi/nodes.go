package httpapi

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/amiinnoriizade-lang/amin-panel/internal/agent"
	"github.com/amiinnoriizade-lang/amin-panel/internal/store"
)

func publicNode(n store.Node) store.Node {
	n.AgentTokenEncrypted = ""
	return n
}

func publicNodes(nodes []store.Node) []store.Node {
	out := make([]store.Node, len(nodes))
	for i := range nodes {
		out[i] = publicNode(nodes[i])
	}
	return out
}

func nodeAgentHandler(db *store.Store, vault *agent.Vault) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/node-agent/"), "/"), "/")
		if len(parts) < 2 || parts[0] == "" {
			writeJSON(w, http.StatusNotFound, response{"error": "node agent route not found"})
			return
		}
		var node store.Node
		found := false
		for _, candidate := range db.Snapshot().Nodes {
			if candidate.ID == parts[0] {
				node, found = candidate, true
				break
			}
		}
		if !found {
			writeJSON(w, http.StatusNotFound, response{"error": "node not found"})
			return
		}
		if node.AgentTokenEncrypted == "" {
			writeJSON(w, http.StatusPreconditionFailed, response{"error": "node agent token is not configured"})
			return
		}
		token, err := vault.Decrypt(node.AgentTokenEncrypted)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, response{"error": "could not decrypt node credential; restore node-token.key"})
			return
		}
		host := node.AgentAddress
		if host == "" {
			host = node.Address
		}
		ip := net.ParseIP(host)
		if ip == nil || !agentAddressAllowed(ip, node.AgentTLS) {
			writeJSON(w, http.StatusBadRequest, response{"error": "refusing unsafe agent address"})
			return
		}
		client, err := agent.NewClient(host, node.AgentPort, node.AgentTLS, token)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, response{"error": err.Error()})
			return
		}

		var raw json.RawMessage
		switch {
		case len(parts) == 2 && parts[1] == "capabilities" && r.Method == http.MethodGet:
			raw, err = client.Capabilities()
		case len(parts) == 2 && parts[1] == "system" && r.Method == http.MethodGet:
			raw, err = client.System()
		case len(parts) == 2 && parts[1] == "inbounds" && r.Method == http.MethodGet:
			raw, err = client.ListInbounds()
		case len(parts) == 2 && parts[1] == "inbounds" && r.Method == http.MethodPost:
			var body json.RawMessage
			body, err = io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
			if err == nil && !json.Valid(body) {
				err = errInvalidAgentJSON
			}
			if err == nil {
				err = client.AddInbound(body)
			}
			if err == nil {
				raw = json.RawMessage(`{"ok":true}`)
			}
		case len(parts) == 3 && parts[1] == "inbounds" && r.Method == http.MethodDelete:
			err = client.DeleteInbound(parts[2])
			if err == nil {
				raw = json.RawMessage(`{"ok":true}`)
			}
		case len(parts) == 4 && parts[1] == "inbounds" && parts[3] == "clients" && r.Method == http.MethodPost:
			var body json.RawMessage
			body, err = io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
			if err == nil && !json.Valid(body) {
				err = errInvalidAgentJSON
			}
			if err == nil {
				err = client.AddClient(parts[2], body)
			}
			if err == nil {
				raw = json.RawMessage(`{"ok":true}`)
			}
		case len(parts) == 4 && parts[1] == "inbounds" && parts[3] == "clients" && r.Method == http.MethodDelete:
			err = client.DeleteClient(parts[2], r.URL.Query().Get("email"))
			if err == nil {
				raw = json.RawMessage(`{"ok":true}`)
			}
		default:
			writeJSON(w, http.StatusNotFound, response{"error": "node agent route not found"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusBadGateway, response{"error": err.Error()})
			return
		}
		if len(raw) == 0 {
			raw = json.RawMessage("{}")
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
	}
}

var errInvalidAgentJSON = agentJSONError("request body must be valid JSON")

type agentJSONError string

func (e agentJSONError) Error() string { return string(e) }

// nodeAgentEndpoint is used by tests to assert that the stored endpoint is parsed
// consistently with the transport policy.
func nodeAgentEndpoint(n store.Node) string {
	scheme := "http"
	if n.AgentTLS {
		scheme = "https"
	}
	host := n.AgentAddress
	if host == "" {
		host = n.Address
	}
	return scheme + "://" + net.JoinHostPort(host, strconv.Itoa(n.AgentPort))
}
