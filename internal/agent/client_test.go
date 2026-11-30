package agent

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestNativeAgentAuthenticatedAPI(t *testing.T) {
	const token = "test-node-token-that-is-long-enough-123456"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token { http.Error(w, "unauthorized", http.StatusUnauthorized); return }
		w.Header().Set("Content-Type", "application/json")
		switch r.Method+" "+r.URL.Path {
		case "GET /api/v1/capabilities":
			_, _ = w.Write([]byte(`{"success":true,"msg":"","obj":{"agentVersion":"0.2.2","xrayManagement":true,"features":["inbounds.list","inbounds.create","inbounds.delete","clients.create","clients.delete"],"protocols":["vless","vmess","trojan","shadowsocks"]}}`))
		case "GET /api/v1/system":
			_, _ = w.Write([]byte(`{"success":true,"msg":"","obj":{"os":"linux","arch":"amd64"}}`))
		case "GET /api/v1/inbounds":
			_, _ = w.Write([]byte(`{"success":true,"msg":"","obj":[{"tag":"edge-vless","port":443,"protocol":"vless","settings":{"clients":[]}}]}`))
		case "POST /api/v1/inbounds":
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["tag"] != "edge-new" { t.Errorf("unexpected inbound request: %#v", body) }
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"success":true,"msg":"inbound created"}`))
		case "DELETE /api/v1/inbounds/edge-new":
			_, _ = w.Write([]byte(`{"success":true,"msg":"inbound deleted"}`))
		case "POST /api/v1/inbounds/edge-vless/clients":
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["email"] != "alice" { t.Errorf("unexpected client request: %#v", body) }
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"success":true,"msg":"client created"}`))
		case "DELETE /api/v1/inbounds/edge-vless/clients":
			if r.URL.Query().Get("email") != "alice" { t.Errorf("email query=%q", r.URL.Query().Get("email")) }
			_, _ = w.Write([]byte(`{"success":true,"msg":"client deleted"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	host, portText, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil { t.Fatal(err) }
	port, _ := strconv.Atoi(portText)
	client, err := NewClient(host, port, false, token)
	if err != nil { t.Fatal(err) }
	if _, err := client.Capabilities(); err != nil { t.Fatal(err) }
	if _, err := client.System(); err != nil { t.Fatal(err) }
	inbounds, err := client.ListInbounds()
	if err != nil || !json.Valid(inbounds) { t.Fatalf("list inbounds: %s %v", inbounds, err) }
	if err := client.AddInbound(json.RawMessage(`{"tag":"edge-new","port":8443,"protocol":"vless","settings":{"clients":[]}}`)); err != nil { t.Fatal(err) }
	if err := client.DeleteInbound("edge-new"); err != nil { t.Fatal(err) }
	if err := client.AddClient("edge-vless", json.RawMessage(`{"email":"alice","id":"123e4567-e89b-12d3-a456-426614174000"}`)); err != nil { t.Fatal(err) }
	if err := client.DeleteClient("edge-vless", "alice"); err != nil { t.Fatal(err) }
}

func TestNewClientRejectsWeakTokensAndInvalidHosts(t *testing.T) {
	if _, err := NewClient("127.0.0.1", 8787, false, "short"); err == nil { t.Fatal("weak token accepted") }
	if _, err := NewClient("example.com", 8787, true, "long-enough-test-node-token-123456"); err == nil { t.Fatal("non-IP endpoint accepted") }
}
