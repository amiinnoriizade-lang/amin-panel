package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/amiinnoriizade-lang/amin-panel/internal/store"
)

func TestAgentAddressPolicy(t *testing.T) {
	for _, tc := range []struct{name, ip string; tls, want bool}{
		{"loopback HTTP","127.0.0.1",false,true},
		{"private HTTP","10.0.0.8",false,true},
		{"public HTTP","45.39.33.48",false,false},
		{"public HTTPS","45.39.33.48",true,true},
		{"invalid address","not-an-ip",true,false},
	} {
		t.Run(tc.name,func(t *testing.T){
			if got:=agentAddressAllowed(net.ParseIP(tc.ip),tc.tls);got!=tc.want{t.Fatalf("agentAddressAllowed(%q,%v)=%v want %v",tc.ip,tc.tls,got,tc.want)}
		})
	}
}

func TestNodeHealthProbeUpdatesStoredNodeStatus(t *testing.T) {
	agent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" { http.NotFound(w,r); return }
		_, _ = w.Write([]byte("{\"ok\":true,\"version\":\"0.2.1\"}"))
	}))
	defer agent.Close()
	port := agent.Listener.Addr().(*net.TCPAddr).Port
	t.Setenv("AMIN_PANEL_DATA", t.TempDir()+"/state.json")
	h := New()

	setup := httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", strings.NewReader("{\"username\":\"admin\",\"password\":\"long-enough-test-password\"}"))
	setupRec := httptest.NewRecorder()
	h.ServeHTTP(setupRec, setup)
	if setupRec.Code != http.StatusCreated { t.Fatalf("setup status=%d body=%s",setupRec.Code,setupRec.Body.String()) }
	cookies := setupRec.Result().Cookies()
	if len(cookies)==0 { t.Fatal("setup did not issue a session cookie") }
	sessionCookie := "amin_session="+cookies[0].Value

	body := fmt.Sprintf("{\"name\":\"test-node\",\"address\":\"45.39.33.48\",\"agentAddress\":\"127.0.0.1\",\"agentPort\":%d,\"agentToken\":\"test-node-token-that-is-long-enough-123456\"}",port)
	create := httptest.NewRequest(http.MethodPost,"/api/v1/nodes",strings.NewReader(body))
	create.Header.Set("Cookie",sessionCookie)
	create.Header.Set("X-AMIN-REQUEST","1")
	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec,create)
	if createRec.Code != http.StatusCreated { t.Fatalf("create status=%d body=%s",createRec.Code,createRec.Body.String()) }
	var created store.Node
	if err:=json.Unmarshal(createRec.Body.Bytes(),&created);err!=nil{t.Fatal(err)}
	if created.ID==""{t.Fatal("created node has no id")}

	check := httptest.NewRequest(http.MethodGet,"/api/v1/nodes/"+created.ID+"/health",nil)
	check.Header.Set("Cookie",sessionCookie)
	checkRec := httptest.NewRecorder()
	h.ServeHTTP(checkRec,check)
	if checkRec.Code != http.StatusOK { t.Fatalf("health status=%d body=%s",checkRec.Code,checkRec.Body.String()) }

	list := httptest.NewRequest(http.MethodGet,"/api/v1/nodes",nil)
	list.Header.Set("Cookie",sessionCookie)
	listRec := httptest.NewRecorder()
	h.ServeHTTP(listRec,list)
	var rows []store.Node
	if err:=json.Unmarshal(listRec.Body.Bytes(),&rows);err!=nil{t.Fatal(err)}
	if len(rows)!=1||rows[0].Status!="online"||rows[0].AgentVersion!="0.2.1"||rows[0].LastSeen==nil {
		t.Fatalf("node health was not persisted: %#v",rows)
	}
	remove:=httptest.NewRequest(http.MethodDelete,"/api/v1/nodes/"+created.ID,nil)
	remove.Header.Set("Cookie",sessionCookie)
	remove.Header.Set("X-AMIN-REQUEST","1")
	removeRec:=httptest.NewRecorder()
	h.ServeHTTP(removeRec,remove)
	if removeRec.Code!=http.StatusOK{t.Fatalf("node delete status=%d body=%s",removeRec.Code,removeRec.Body.String())}
	listAfter:=httptest.NewRecorder()
	h.ServeHTTP(listAfter,list)
	if listAfter.Code!=http.StatusOK||listAfter.Body.String()!="[]\n"{t.Fatalf("node was not removed: status=%d body=%s",listAfter.Code,listAfter.Body.String())}
}

func TestNativeNodeAgentHealthAndAuthenticatedManagement(t *testing.T) {
	const token = "test-node-token-that-is-long-enough-123456"
	agentServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/health" {
			_, _ = w.Write([]byte(`{"success":true,"msg":"","obj":{"service":"amin-node-agent","version":"0.2.2","uptimeSeconds":10}}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"msg":"unauthorized"}`))
			return
		}
		switch r.Method+" "+r.URL.Path {
		case "GET /api/v1/capabilities":
			_, _ = w.Write([]byte(`{"success":true,"msg":"","obj":{"agentVersion":"0.2.2","features":["inbounds.list","inbounds.create","inbounds.delete","clients.create","clients.delete"],"protocols":["vless","vmess","trojan","shadowsocks"],"xrayManagement":true}}`))
		case "GET /api/v1/inbounds":
			_, _ = w.Write([]byte(`{"success":true,"msg":"","obj":[{"tag":"edge-vless","port":443,"protocol":"vless","settings":{"clients":[]}}]}`))
		case "POST /api/v1/inbounds":
			_, _ = w.Write([]byte(`{"success":true,"msg":"inbound created"}`))
		case "DELETE /api/v1/inbounds/edge-vless":
			_, _ = w.Write([]byte(`{"success":true,"msg":"inbound deleted"}`))
		case "POST /api/v1/inbounds/edge-vless/clients":
			_, _ = w.Write([]byte(`{"success":true,"msg":"client created"}`))
		case "DELETE /api/v1/inbounds/edge-vless/clients":
			_, _ = w.Write([]byte(`{"success":true,"msg":"client deleted"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer agentServer.Close()
	host, portText, err := net.SplitHostPort(agentServer.Listener.Addr().String())
	if err != nil { t.Fatal(err) }
	port, _ := strconv.Atoi(portText)
	dataPath := t.TempDir()+"/state.json"
	t.Setenv("AMIN_PANEL_DATA", dataPath)
	h := New()
	setup := httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", strings.NewReader(`{"username":"admin","password":"long-enough-test-password"}`))
	setupRec := httptest.NewRecorder()
	h.ServeHTTP(setupRec, setup)
	if setupRec.Code != http.StatusCreated { t.Fatalf("setup status=%d body=%s", setupRec.Code, setupRec.Body.String()) }
	cookie := "amin_session="+setupRec.Result().Cookies()[0].Value

	body := fmt.Sprintf(`{"name":"edge-node","address":"45.39.33.48","agentAddress":%q,"agentPort":%d,"agentToken":%q}`, host, port, token)
	create := httptest.NewRequest(http.MethodPost, "/api/v1/nodes", strings.NewReader(body))
	create.Header.Set("Cookie", cookie)
	create.Header.Set("X-AMIN-REQUEST", "1")
	created := httptest.NewRecorder()
	h.ServeHTTP(created, create)
	if created.Code != http.StatusCreated { t.Fatalf("create node status=%d body=%s", created.Code, created.Body.String()) }
	if strings.Contains(created.Body.String(), token) || strings.Contains(created.Body.String(), "agentTokenEncrypted") { t.Fatalf("node credential leaked in create response: %s", created.Body.String()) }
	var node store.Node
	if err := json.Unmarshal(created.Body.Bytes(), &node); err != nil { t.Fatal(err) }

	onDisk, err := os.ReadFile(dataPath)
	if err != nil { t.Fatal(err) }
	if strings.Contains(string(onDisk), token) { t.Fatal("plaintext node token was persisted") }

	check := httptest.NewRequest(http.MethodGet, "/api/v1/nodes/"+node.ID+"/health", nil)
	check.Header.Set("Cookie", cookie)
	checked := httptest.NewRecorder()
	h.ServeHTTP(checked, check)
	if checked.Code != http.StatusOK { t.Fatalf("health status=%d body=%s", checked.Code, checked.Body.String()) }
	if !strings.Contains(checked.Body.String(), "0.2.2") { t.Fatalf("agent version missing from health: %s", checked.Body.String()) }

	call := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Cookie", cookie)
		if method != http.MethodGet { req.Header.Set("X-AMIN-REQUEST", "1") }
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	caps := call(http.MethodGet, "/api/v1/node-agent/"+node.ID+"/capabilities", "")
	if caps.Code != http.StatusOK || !strings.Contains(caps.Body.String(), "xrayManagement") { t.Fatalf("capabilities status=%d body=%s", caps.Code, caps.Body.String()) }
	inbounds := call(http.MethodGet, "/api/v1/node-agent/"+node.ID+"/inbounds", "")
	if inbounds.Code != http.StatusOK || !strings.Contains(inbounds.Body.String(), "edge-vless") { t.Fatalf("inbounds status=%d body=%s", inbounds.Code, inbounds.Body.String()) }
	add := call(http.MethodPost, "/api/v1/node-agent/"+node.ID+"/inbounds", `{"tag":"edge-new","port":8443,"protocol":"vless","settings":{"clients":[]}}`)
	if add.Code != http.StatusOK { t.Fatalf("add inbound status=%d body=%s", add.Code, add.Body.String()) }
	addClient := call(http.MethodPost, "/api/v1/node-agent/"+node.ID+"/inbounds/edge-vless/clients", `{"email":"alice","id":"123e4567-e89b-12d3-a456-426614174000"}`)
	if addClient.Code != http.StatusOK { t.Fatalf("add client status=%d body=%s", addClient.Code, addClient.Body.String()) }
	delClient := call(http.MethodDelete, "/api/v1/node-agent/"+node.ID+"/inbounds/edge-vless/clients?email=alice", "")
	if delClient.Code != http.StatusOK { t.Fatalf("delete client status=%d body=%s", delClient.Code, delClient.Body.String()) }
}

func TestHealth(t *testing.T) {
	t.Setenv("AMIN_PANEL_DATA", t.TempDir()+"/state.json")
	r := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	w := httptest.NewRecorder()
	New().ServeHTTP(w, r)
	if w.Code != http.StatusOK { t.Fatalf("status = %d", w.Code) }
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil { t.Fatal(err) }
	if body["ok"] != true || body["service"] != "amin-panel" { t.Fatalf("unexpected body: %#v", body) }
}

func TestCapabilitiesDoNotClaimUnimplementedProtocols(t *testing.T) {
	t.Setenv("AMIN_PANEL_DATA", t.TempDir()+"/state.json")
	t.Setenv("AMIN_ENGINE_BASE_URL","")
	t.Setenv("AMIN_ENGINE_USERNAME","")
	t.Setenv("AMIN_ENGINE_PASSWORD","")
	r := httptest.NewRequest(http.MethodGet, "/api/v1/capabilities", nil)
	w := httptest.NewRecorder()
	New().ServeHTTP(w, r)
	if w.Code != http.StatusOK { t.Fatalf("status = %d", w.Code) }
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil { t.Fatal(err) }
	protocols, ok := body["protocols"].([]any)
	if !ok || len(protocols) != 0 { t.Fatalf("foundation must not advertise unimplemented protocols: %#v", body["protocols"]) }
	if body["engineBridge"] != true || body["engineConfigured"] != false { t.Fatalf("unexpected engine capability status: %#v",body) }
}

func TestFlattenEngineClientsUsesProtocolIdentityAndInbound(t *testing.T) {
	settings,_:=json.Marshal(map[string]any{"clients":[]any{map[string]any{"id":"uuid-1","email":"alice","enable":true}}})
	inbound,_:=json.Marshal(map[string]any{"id":7,"remark":"edge-vless","port":443,"protocol":"vless","settings":string(settings)})
	rows:=flattenEngineClients([]json.RawMessage{inbound},[]string{"ALICE"},map[string]int64{"alice":1730000000},true)
	if len(rows)!=1 { t.Fatalf("rows=%#v",rows) }
	if rows[0]["inboundId"]!=7 || rows[0]["identity"]!="uuid-1" || rows[0]["email"]!="alice" {
		t.Fatalf("unexpected flattened client: %#v",rows[0])
	}
	if rows[0]["online"] != true || rows[0]["lastOnline"] != int64(1730000000) {
		t.Fatalf("live state was not projected: %#v", rows[0])
	}
}

func TestClientIdentityUsesPasswordForUserPasswordProtocols(t *testing.T) {
	got:=clientIdentity("l2tp",map[string]any{"id":"alice","password":"secret"})
	if got!="secret" { t.Fatalf("identity=%q, want password",got) }
}

func TestEngineProtocolAllowlistIncludesXrayAndVPNProtocols(t *testing.T) {
	for _, protocol := range []string{
		"pptp", "l2tp", "l2tp-raw", "openvpn", "openconnect", "sstp", "ikev2",
		"wireguard", "wg-c", "amneziawg", "awg", "gre", "mtproto", "ssh",
		"vless", "vmess", "trojan", "shadowsocks", "anytls", "tuic", "naive",
		"hysteria", "hysteria2",
	} {
		if !validProtocol(protocol) {
			t.Errorf("validProtocol(%q) = false", protocol)
		}
	}
}


func TestCapabilitiesReportConfiguredEngineWithoutClaimingProtocolAcceptance(t *testing.T) {
	t.Setenv("AMIN_PANEL_DATA", t.TempDir()+"/state.json")
	t.Setenv("AMIN_ENGINE_BASE_URL","http://127.0.0.1:2053/panel")
	t.Setenv("AMIN_ENGINE_USERNAME","admin")
	t.Setenv("AMIN_ENGINE_PASSWORD","test-secret")
	r:=httptest.NewRequest(http.MethodGet,"/api/v1/capabilities",nil)
	w:=httptest.NewRecorder();New().ServeHTTP(w,r)
	var body map[string]any
	if err:=json.Unmarshal(w.Body.Bytes(),&body);err!=nil{t.Fatal(err)}
	if body["engineConfigured"]!=true||body["engineBridge"]!=true{t.Fatalf("engine was not reported configured: %#v",body)}
	if protocols,ok:=body["protocols"].([]any);!ok||len(protocols)!=0{t.Fatalf("unverified protocols were advertised: %#v",body["protocols"])}
}


func TestInboundPatchAPIUsesAuthenticatedEngineBridge(t *testing.T) {
	engineServer:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path=="/panel/login"{http.SetCookie(w,&http.Cookie{Name:"vpn-ui",Value:"session",Path:"/panel"});_,_=w.Write([]byte(`{"success":true}`));return}
		if r.URL.Path=="/panel/panel/api/inbounds/list"{_,_=w.Write([]byte(`{"success":true,"obj":[{"id":17,"protocol":"vless"}]}`));return}
		if r.URL.Path!="/panel/panel/api/inbounds/update/17"{http.NotFound(w,r);return}
		if err:=r.ParseForm();err!=nil{t.Error(err)}
		if r.Form.Get("remark")!="updated-from-panel"||r.Form.Get("protocol")!="vless"{t.Errorf("unexpected inbound update form: %#v",r.Form)}
		_,_=w.Write([]byte(`{"success":true,"obj":{"id":17,"remark":"updated-from-panel"}}`))
	}))
	defer engineServer.Close()
	t.Setenv("AMIN_PANEL_DATA",t.TempDir()+"/panel.json")
	t.Setenv("AMIN_ENGINE_BASE_URL",engineServer.URL+"/panel")
	t.Setenv("AMIN_ENGINE_USERNAME","admin")
	t.Setenv("AMIN_ENGINE_PASSWORD","engine-secret")
	h:=New()
	setup:=httptest.NewRequest(http.MethodPost,"/api/v1/auth/setup",strings.NewReader(`{"username":"admin","password":"long-enough-test-password"}`))
	setupRec:=httptest.NewRecorder();h.ServeHTTP(setupRec,setup)
	if setupRec.Code!=http.StatusCreated{t.Fatalf("setup status=%d body=%s",setupRec.Code,setupRec.Body.String())}
	cookie:="amin_session="+setupRec.Result().Cookies()[0].Value
	body:=`{"name":"updated-from-panel","protocol":"vless","port":8443,"enabled":true,"settings":{"clients":[],"decryption":"none"},"streamSettings":{},"sniffing":{}}`
	req:=httptest.NewRequest(http.MethodPatch,"/api/v1/engine/inbounds/17",strings.NewReader(body))
	req.Header.Set("Cookie",cookie);req.Header.Set("X-AMIN-REQUEST","1")
	rec:=httptest.NewRecorder();h.ServeHTTP(rec,req)
	if rec.Code!=http.StatusOK||!strings.Contains(rec.Body.String(),"updated-from-panel"){t.Fatalf("patch status=%d body=%s",rec.Code,rec.Body.String())}
}


func TestSubscriptionRequiresAndTracksLiveEngineClient(t *testing.T) {
	var enabled = true
	expired := false
	engineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/panel/login":
			http.SetCookie(w, &http.Cookie{Name: "vpn-ui", Value: "session", Path: "/panel"})
			_, _ = w.Write([]byte(`{"success":true,"msg":""}`))
		case "/panel/panel/api/inbounds/list":
			flag := "true"
			if !enabled { flag = "false" }
			expiry := "0"
			if expired { expiry = "1" }
			body := `{"success":true,"msg":"","obj":[{"id":7,"protocol":"vless","port":443,"enable":true,"streamSettings":"{\"network\":\"tcp\",\"security\":\"none\"}","settings":"{\"clients\":[{\"id\":\"client-uuid-7\",\"email\":\"alice\",\"enable\":` + flag + `,\"expiryTime\":` + expiry + `}]}"}]}`
			_, _ = w.Write([]byte(body))
		default:
			http.NotFound(w, r)
		}
	}))
	defer engineServer.Close()
	t.Setenv("AMIN_PANEL_DATA", t.TempDir()+"/state.json")
	t.Setenv("AMIN_ENGINE_BASE_URL", engineServer.URL+"/panel")
	t.Setenv("AMIN_ENGINE_USERNAME", "admin")
	t.Setenv("AMIN_ENGINE_PASSWORD", "engine-secret")
	h := New()
	setup := httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", strings.NewReader(`{"username":"admin","password":"long-enough-test-password"}`))
	setupRec := httptest.NewRecorder()
	h.ServeHTTP(setupRec, setup)
	if setupRec.Code != http.StatusCreated { t.Fatalf("setup status=%d body=%s", setupRec.Code, setupRec.Body.String()) }
	cookie := "amin_session="+setupRec.Result().Cookies()[0].Value
	create := httptest.NewRequest(http.MethodPost, "/api/v1/subscriptions", strings.NewReader(`{"name":"alice","content":"dmxlc3M6Ly9jbGllbnQ=","inboundId":7,"identity":"client-uuid-7"}`))
	create.Header.Set("Cookie", cookie)
	create.Header.Set("X-AMIN-REQUEST", "1")
	created := httptest.NewRecorder()
	h.ServeHTTP(created, create)
	if created.Code != http.StatusCreated { t.Fatalf("create status=%d body=%s", created.Code, created.Body.String()) }
	var result struct { Token string `json:"token"` }
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil || len(result.Token) != 48 { t.Fatalf("invalid create response: %s (%v)", created.Body.String(), err) }
	public := httptest.NewRequest(http.MethodGet, "/sub/"+result.Token, nil)
	publicRec := httptest.NewRecorder()
	h.ServeHTTP(publicRec, public)
	if publicRec.Code != http.StatusOK || !strings.Contains(decodeSubscriptionBody(publicRec.Body.String()), "vless://client-uuid-7@example.com:443") { t.Fatalf("live subscription status=%d body=%q", publicRec.Code, publicRec.Body.String()) }
	enabled = false
	publicRec = httptest.NewRecorder()
	h.ServeHTTP(publicRec, public)
	if publicRec.Code != http.StatusNotFound { t.Fatalf("disabled client subscription status=%d body=%q, want 404", publicRec.Code, publicRec.Body.String()) }
	enabled = true
	expired = true
	publicRec = httptest.NewRecorder()
	h.ServeHTTP(publicRec, public)
	if publicRec.Code != http.StatusNotFound { t.Fatalf("expired client subscription status=%d body=%q, want 404", publicRec.Code, publicRec.Body.String()) }
	expired = false
	revoke := httptest.NewRequest(http.MethodDelete, "/api/v1/subscriptions/"+result.Token, strings.NewReader(`{}`))
	revoke.Header.Set("Cookie", cookie)
	revoke.Header.Set("X-AMIN-REQUEST", "1")
	revokeRec := httptest.NewRecorder()
	h.ServeHTTP(revokeRec, revoke)
	if revokeRec.Code != http.StatusOK { t.Fatalf("revoke status=%d body=%s", revokeRec.Code, revokeRec.Body.String()) }
	publicRec = httptest.NewRecorder()
	h.ServeHTTP(publicRec, public)
	if publicRec.Code != http.StatusNotFound { t.Fatalf("revoked subscription status=%d body=%q, want 404", publicRec.Code, publicRec.Body.String()) }
}


func TestResellerAccountsAreIsolatedFromAdminAPIs(t *testing.T) {
	t.Setenv("AMIN_PANEL_DATA", t.TempDir()+"/state.json")
	h := New()
	setup := httptest.NewRecorder()
	h.ServeHTTP(setup, httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", strings.NewReader(`{"username":"admin","password":"long-enough-test-password"}`)))
	if setup.Code != http.StatusCreated { t.Fatalf("setup status=%d body=%s", setup.Code, setup.Body.String()) }
	adminCookie := setup.Result().Cookies()[0]
	create := httptest.NewRequest(http.MethodPost, "/api/v1/resellers", strings.NewReader(`{"username":"sales-one","password":"reseller-long-password","enable":true,"unlimited":true,"inboundIds":[]}`))
	create.AddCookie(adminCookie); create.Header.Set("X-AMIN-REQUEST","1")
	created := httptest.NewRecorder(); h.ServeHTTP(created,create)
	if created.Code != http.StatusCreated { t.Fatalf("create reseller status=%d body=%s",created.Code,created.Body.String()) }
	if strings.Contains(created.Body.String(),"passwordHash")||strings.Contains(created.Body.String(),"Salt"){t.Fatalf("reseller secret leaked: %s",created.Body.String())}
	login := httptest.NewRequest(http.MethodPost,"/api/v1/auth/login",strings.NewReader(`{"username":"sales-one","password":"reseller-long-password"}`))
	logged := httptest.NewRecorder();h.ServeHTTP(logged,login)
	if logged.Code != http.StatusOK { t.Fatalf("reseller login status=%d body=%s",logged.Code,logged.Body.String()) }
	if !strings.Contains(logged.Body.String(),`"role":"reseller"`){t.Fatalf("reseller role missing: %s",logged.Body.String())}
	resellerCookie := logged.Result().Cookies()[0]
	for _,path:=range []string{"/api/v1/resellers","/api/v1/engine/clients","/api/v1/nodes"}{
		req:=httptest.NewRequest(http.MethodGet,path,nil);req.AddCookie(resellerCookie);rec:=httptest.NewRecorder();h.ServeHTTP(rec,req)
		if rec.Code!=http.StatusForbidden{t.Errorf("reseller access to %s status=%d body=%s; want 403",path,rec.Code,rec.Body.String())}
	}
}


func TestResellerCreateClientReservesTrafficAndScopesOwnership(t *testing.T) {
	engineClient:=""
	engineServer:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		w.Header().Set("Content-Type","application/json")
		switch r.URL.Path{
		case "/panel/login":http.SetCookie(w,&http.Cookie{Name:"vpn-ui",Value:"session",Path:"/panel"});_,_=w.Write([]byte(`{"success":true}`))
		case "/panel/panel/api/inbounds/list":
			clientsJSON:=`[]`;if engineClient!=""{clientsJSON=`[`+engineClient+`]`};settingsJSON,_:=json.Marshal(map[string]json.RawMessage{"clients":json.RawMessage(clientsJSON)});body,_:=json.Marshal(map[string]any{"success":true,"obj":[]any{map[string]any{"id":7,"protocol":"vless","port":443,"enable":true,"settings":string(settingsJSON)}}});_,_=w.Write(body)
		case "/panel/panel/api/inbounds/addClient":
			if err:=r.ParseForm();err!=nil{t.Error(err)}
			if r.Form.Get("id")!="7"||r.Form.Get("protocol")!="vless"{t.Errorf("unexpected add client form: %v",r.Form)}
			var posted map[string]any;if err:=json.Unmarshal([]byte(r.Form.Get("settings")),&posted);err!=nil{t.Error(err)}else if arr,ok:=posted["clients"].([]any);ok&&len(arr)==1{raw,_:=json.Marshal(arr[0]);engineClient=string(raw)}
			_,_=w.Write([]byte(`{"success":true,"obj":null}`))
		case "/panel/panel/api/inbounds/updateClient/client-uuid-7":
			if err:=r.ParseForm();err!=nil{t.Error(err)};var posted map[string]any;if err:=json.Unmarshal([]byte(r.Form.Get("settings")),&posted);err!=nil{t.Error(err)}else if arr,ok:=posted["clients"].([]any);ok&&len(arr)==1{raw,_:=json.Marshal(arr[0]);engineClient=string(raw)};_,_=w.Write([]byte(`{"success":true,"obj":null}`))
		case "/panel/panel/api/inbounds/7/delClient/client-uuid-7":engineClient="";_,_=w.Write([]byte(`{"success":true,"obj":null}`))
		default:http.NotFound(w,r)
		}
	}))
	defer engineServer.Close()
	dataPath:=t.TempDir()+"/state.json";t.Setenv("AMIN_PANEL_DATA",dataPath);t.Setenv("AMIN_ENGINE_BASE_URL",engineServer.URL+"/panel");t.Setenv("AMIN_ENGINE_USERNAME","admin");t.Setenv("AMIN_ENGINE_PASSWORD","engine-secret")
	h:=New()
	setup:=httptest.NewRecorder();h.ServeHTTP(setup,httptest.NewRequest(http.MethodPost,"/api/v1/auth/setup",strings.NewReader(`{"username":"admin","password":"long-enough-test-password"}`)))
	adminCookie:=setup.Result().Cookies()[0]
	createReseller:=httptest.NewRequest(http.MethodPost,"/api/v1/resellers",strings.NewReader(`{"username":"sales-two","password":"reseller-long-password","enable":true,"unlimited":false,"allowanceBytes":2147483648,"daysPerGb":2,"inboundIds":[7]}`));createReseller.AddCookie(adminCookie);createReseller.Header.Set("X-AMIN-REQUEST","1")
	resellerRec:=httptest.NewRecorder();h.ServeHTTP(resellerRec,createReseller)
	if resellerRec.Code!=http.StatusCreated{t.Fatalf("create reseller status=%d body=%s",resellerRec.Code,resellerRec.Body.String())}
	login:=httptest.NewRecorder();h.ServeHTTP(login,httptest.NewRequest(http.MethodPost,"/api/v1/auth/login",strings.NewReader(`{"username":"sales-two","password":"reseller-long-password"}`)))
	resellerCookie:=login.Result().Cookies()[0]
	body:=`{"inboundId":7,"settings":{"clients":[{"id":"client-uuid-7","email":"sales-user","enable":true,"totalGB":1073741824,"expiryTime":1,"externalProxy":[{"dest":"example.invalid","port":443}]}]}}`
	createClient:=httptest.NewRequest(http.MethodPost,"/api/v1/reseller/clients",strings.NewReader(body));createClient.AddCookie(resellerCookie);createClient.Header.Set("X-AMIN-REQUEST","1")
	created:=httptest.NewRecorder();h.ServeHTTP(created,createClient)
	if created.Code!=http.StatusCreated{t.Fatalf("create client status=%d body=%s",created.Code,created.Body.String())}
	var createdClient map[string]any;if err:=json.Unmarshal([]byte(engineClient),&createdClient);err!=nil{t.Fatal(err)};if _,ok:=createdClient["externalProxy"];ok{t.Fatalf("external proxy leaked into reseller client: %s",engineClient)};if numericValue(createdClient["expiryTime"])<float64(time.Now().Add(24*time.Hour).UnixMilli()){t.Fatalf("forced expiry was not applied: %s",engineClient)}
	st,err:=store.Open(dataPath);if err!=nil{t.Fatal(err)};snapshot:=st.Snapshot()
	if len(snapshot.ResellerClients)!=1||snapshot.ResellerClients[0].Identity!="client-uuid-7"{t.Fatalf("ownership not recorded: %#v",snapshot.ResellerClients)}
	if len(snapshot.Resellers)!=1||snapshot.Resellers[0].SpentBytes!=1073741824{t.Fatalf("balance not reserved: %#v",snapshot.Resellers)}
	patchBody:=`{"settings":{"clients":[{"id":"client-uuid-7","email":"sales-user","enable":true,"totalGB":2147483648}]}}`;patch:=httptest.NewRequest(http.MethodPatch,"/api/v1/reseller/clients/7/client-uuid-7",strings.NewReader(patchBody));patch.AddCookie(resellerCookie);patch.Header.Set("X-AMIN-REQUEST","1");patchRec:=httptest.NewRecorder();h.ServeHTTP(patchRec,patch);if patchRec.Code!=http.StatusOK{t.Fatalf("top-up status=%d body=%s",patchRec.Code,patchRec.Body.String())}
	st,err=store.Open(dataPath);if err!=nil{t.Fatal(err)};snapshot=st.Snapshot();if snapshot.Resellers[0].SpentBytes!=2147483648||snapshot.ResellerClients[0].ChargedBytes!=2147483648{t.Fatalf("top-up ledger mismatch: %#v %#v",snapshot.Resellers,snapshot.ResellerClients)}
	subReq:=httptest.NewRequest(http.MethodPost,"/api/v1/reseller/subscriptions",strings.NewReader(`{"name":"sales-user","content":"dmxlc3M6Ly9jbGllbnQ=","inboundId":7,"identity":"client-uuid-7"}`));subReq.AddCookie(resellerCookie);subReq.Header.Set("X-AMIN-REQUEST","1");subRec:=httptest.NewRecorder();h.ServeHTTP(subRec,subReq);if subRec.Code!=http.StatusCreated{t.Fatalf("subscription create status=%d body=%s",subRec.Code,subRec.Body.String())};var subResult struct{Token string `json:"token"`};if err:=json.Unmarshal(subRec.Body.Bytes(),&subResult);err!=nil||len(subResult.Token)!=48{t.Fatalf("invalid subscription response: %s (%v)",subRec.Body.String(),err)}
	publicReq:=httptest.NewRequest(http.MethodGet,"/sub/"+subResult.Token,nil);publicRec:=httptest.NewRecorder();h.ServeHTTP(publicRec,publicReq);if publicRec.Code!=http.StatusOK||!strings.Contains(decodeSubscriptionBody(publicRec.Body.String()),"vless://client-uuid-7"){t.Fatalf("public subscription status=%d body=%q",publicRec.Code,publicRec.Body.String())}
	deleteReq:=httptest.NewRequest(http.MethodDelete,"/api/v1/reseller/clients/7/client-uuid-7",strings.NewReader(`{}`));deleteReq.AddCookie(resellerCookie);deleteReq.Header.Set("X-AMIN-REQUEST","1");deleteRec:=httptest.NewRecorder();h.ServeHTTP(deleteRec,deleteReq);if deleteRec.Code!=http.StatusOK{t.Fatalf("delete status=%d body=%s",deleteRec.Code,deleteRec.Body.String())}
	st,err=store.Open(dataPath);if err!=nil{t.Fatal(err)};snapshot=st.Snapshot();if snapshot.Resellers[0].SpentBytes!=0||len(snapshot.ResellerClients)!=0{t.Fatalf("delete refund mismatch: %#v %#v",snapshot.Resellers,snapshot.ResellerClients)}
	publicRec=httptest.NewRecorder();h.ServeHTTP(publicRec,publicReq);if publicRec.Code!=http.StatusNotFound{t.Fatalf("subscription should stop after client deletion, status=%d body=%q",publicRec.Code,publicRec.Body.String())}
	revoke:=httptest.NewRequest(http.MethodDelete,"/api/v1/reseller/subscriptions/"+subResult.Token,strings.NewReader(`{}`));revoke.AddCookie(resellerCookie);revoke.Header.Set("X-AMIN-REQUEST","1");revokeRec:=httptest.NewRecorder();h.ServeHTTP(revokeRec,revoke);if revokeRec.Code!=http.StatusOK{t.Fatalf("reseller subscription revoke status=%d body=%s",revokeRec.Code,revokeRec.Body.String())}
}

func decodeSubscriptionBody(body string)string{decoded,err:=base64.StdEncoding.DecodeString(body);if err!=nil{return body};return string(decoded)}

func TestTelegramShopReceiptApprovalProvisionsClientAndSubscription(t *testing.T) {
 engineClient := ""
 addCalls := 0
 engineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
  w.Header().Set("Content-Type", "application/json")
  switch r.URL.Path {
  case "/panel/login":
   http.SetCookie(w, &http.Cookie{Name:"vpn-ui", Value:"session", Path:"/panel"})
   _, _ = w.Write([]byte("{\"success\":true}"))
  case "/panel/panel/api/inbounds/list":
   clientsJSON := "[]"
   if engineClient != "" { clientsJSON = "[" + engineClient + "]" }
   settingsJSON, _ := json.Marshal(map[string]json.RawMessage{"clients":json.RawMessage(clientsJSON)})
   body, _ := json.Marshal(map[string]any{"success":true, "obj":[]any{map[string]any{"id":7,"protocol":"vless","port":443,"enable":true,"settings":string(settingsJSON),"streamSettings":"{\"network\":\"tcp\",\"security\":\"none\"}"}}})
   _, _ = w.Write(body)
  case "/panel/panel/api/inbounds/addClient":
   addCalls++
   if err := r.ParseForm(); err != nil { t.Error(err) }
   var posted map[string]any
   if err := json.Unmarshal([]byte(r.Form.Get("settings")), &posted); err != nil { t.Error(err) } else if arr, ok := posted["clients"].([]any); ok && len(arr)==1 {
    raw, _ := json.Marshal(arr[0]); engineClient = string(raw)
   }
   _, _ = w.Write([]byte("{\"success\":true,\"obj\":null}"))
  default: http.NotFound(w,r)
  }
 }))
 defer engineServer.Close()
 dataPath := t.TempDir()+"/state.json"
 t.Setenv("AMIN_PANEL_DATA",dataPath)
 t.Setenv("AMIN_ENGINE_BASE_URL",engineServer.URL+"/panel")
 t.Setenv("AMIN_ENGINE_USERNAME","admin")
 t.Setenv("AMIN_ENGINE_PASSWORD","engine-secret")
 t.Setenv("AMIN_TELEGRAM_SHOP_TOKEN",strings.Repeat("a",64))
 t.Setenv("AMIN_PANEL_PUBLIC_URL","https://panel.example.com")
 h := New()
 setup := httptest.NewRecorder()
 h.ServeHTTP(setup,httptest.NewRequest(http.MethodPost,"/api/v1/auth/setup",strings.NewReader("{\"username\":\"admin\",\"password\":\"long-enough-test-password\"}")))
 if setup.Code != http.StatusCreated { t.Fatalf("setup=%d %s",setup.Code,setup.Body.String()) }
 adminCookie := setup.Result().Cookies()[0]
 planBody := "{\"name\":\"VLESS 1GB\",\"description\":\"Test plan\",\"inboundId\":7,\"protocol\":\"vless\",\"quotaBytes\":1073741824,\"durationDays\":30,\"priceMinor\":500,\"currency\":\"EUR\",\"enabled\":true}"
 planReq := httptest.NewRequest(http.MethodPost,"/api/v1/shop/plans",strings.NewReader(planBody)); planReq.AddCookie(adminCookie); planReq.Header.Set("X-AMIN-REQUEST","1")
 planRec := httptest.NewRecorder(); h.ServeHTTP(planRec,planReq)
 if planRec.Code != http.StatusCreated { t.Fatalf("plan create=%d %s",planRec.Code,planRec.Body.String()) }
 var plan map[string]any; if err:=json.Unmarshal(planRec.Body.Bytes(),&plan);err!=nil{t.Fatal(err)}; planID:=plan["id"].(string)
 botToken:=strings.Repeat("a",64)
 botReq:=httptest.NewRequest(http.MethodGet,"/api/v1/shop/bot/plans",nil);botReq.RemoteAddr="127.0.0.1:1234";botReq.Header.Set("X-AMIN-BOT-TOKEN",botToken);botRec:=httptest.NewRecorder();h.ServeHTTP(botRec,botReq)
 if botRec.Code!=http.StatusOK||!strings.Contains(botRec.Body.String(),planID){t.Fatalf("bot plans=%d %s",botRec.Code,botRec.Body.String())}
 orderBody:="{\"telegramUserId\":12345,\"telegramUsername\":\"buyer\",\"planId\":\""+planID+"\",\"clientName\":\"Buyer VPN\"}"
 orderReq:=httptest.NewRequest(http.MethodPost,"/api/v1/shop/bot/orders",strings.NewReader(orderBody));orderReq.RemoteAddr="127.0.0.1:1234";orderReq.Header.Set("X-AMIN-BOT-TOKEN",botToken);orderRec:=httptest.NewRecorder();h.ServeHTTP(orderRec,orderReq)
 if orderRec.Code!=http.StatusCreated{t.Fatalf("order create=%d %s",orderRec.Code,orderRec.Body.String())}
 var order map[string]any;if err:=json.Unmarshal(orderRec.Body.Bytes(),&order);err!=nil{t.Fatal(err)};orderID:=order["orderId"].(string)
 receiptReq:=httptest.NewRequest(http.MethodPost,"/api/v1/shop/bot/orders/"+orderID+"/receipt",strings.NewReader("{\"telegramUserId\":12345,\"fileId\":\"telegram-file-id\",\"caption\":\"paid\"}"));receiptReq.RemoteAddr="127.0.0.1:1234";receiptReq.Header.Set("X-AMIN-BOT-TOKEN",botToken);receiptRec:=httptest.NewRecorder();h.ServeHTTP(receiptRec,receiptReq)
 if receiptRec.Code!=http.StatusOK{t.Fatalf("receipt=%d %s",receiptRec.Code,receiptRec.Body.String())}
 approveReq:=httptest.NewRequest(http.MethodPost,"/api/v1/shop/orders/"+orderID+"/approve",strings.NewReader("{}"));approveReq.AddCookie(adminCookie);approveReq.Header.Set("X-AMIN-REQUEST","1");approveRec:=httptest.NewRecorder();h.ServeHTTP(approveRec,approveReq)
 if approveRec.Code!=http.StatusOK{t.Fatalf("approve=%d %s",approveRec.Code,approveRec.Body.String())};if addCalls!=1{t.Fatalf("engine AddClient calls=%d want 1",addCalls)}
 var delivered map[string]any;if err:=json.Unmarshal(approveRec.Body.Bytes(),&delivered);err!=nil{t.Fatal(err)}
 token,ok:=delivered["subscriptionToken"].(string);if !ok||len(token)!=48||delivered["status"]!="delivered"{t.Fatalf("approval response=%s",approveRec.Body.String())}
 approveAgain:=httptest.NewRecorder();h.ServeHTTP(approveAgain,approveReq);if approveAgain.Code!=http.StatusOK||addCalls!=1{t.Fatalf("approval retry=%d body=%s AddClient calls=%d",approveAgain.Code,approveAgain.Body.String(),addCalls)}
 orderStatus:=httptest.NewRequest(http.MethodGet,"/api/v1/shop/bot/orders/"+orderID+"?telegramUserId=12345",nil);orderStatus.RemoteAddr="127.0.0.1:1234";orderStatus.Header.Set("X-AMIN-BOT-TOKEN",botToken);statusRec:=httptest.NewRecorder();h.ServeHTTP(statusRec,orderStatus)
 if statusRec.Code!=http.StatusOK||!strings.Contains(statusRec.Body.String(),token){t.Fatalf("bot order status=%d %s",statusRec.Code,statusRec.Body.String())}
 wrongUser:=httptest.NewRequest(http.MethodGet,"/api/v1/shop/bot/orders/"+orderID+"?telegramUserId=99999",nil);wrongUser.RemoteAddr="127.0.0.1:1234";wrongUser.Header.Set("X-AMIN-BOT-TOKEN",botToken);wrongRec:=httptest.NewRecorder();h.ServeHTTP(wrongRec,wrongUser);if wrongRec.Code!=http.StatusNotFound{t.Fatalf("cross-user order status=%d body=%s",wrongRec.Code,wrongRec.Body.String())}
 publicReq:=httptest.NewRequest(http.MethodGet,"/sub/"+token,nil);publicRec:=httptest.NewRecorder();h.ServeHTTP(publicRec,publicReq);if publicRec.Code!=http.StatusOK||!strings.Contains(decodeSubscriptionBody(publicRec.Body.String()),"vless://"){t.Fatalf("shop subscription=%d %q",publicRec.Code,publicRec.Body.String())}
 pageReq:=httptest.NewRequest(http.MethodGet,"/subscription/"+token,nil);pageRec:=httptest.NewRecorder();h.ServeHTTP(pageRec,pageReq);if pageRec.Code!=http.StatusOK||!strings.Contains(pageRec.Body.String(),"Buyer VPN")||!strings.Contains(pageRec.Body.String(),"/sub/"+token){t.Fatalf("customer subscription page=%d %q",pageRec.Code,pageRec.Body.String())}
}

func TestOpenVPNSubscriptionServesLiveProfileAndCustomerCredentials(t *testing.T) {
 enabled:=true
 engineServer:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Content-Type","application/json")
  switch r.URL.Path{
  case "/panel/panel/api/inbounds/list":
   settings,_:=json.Marshal(map[string]any{"clients":[]any{map[string]any{"id":"alice","email":"alice","password":"client-secret","enable":enabled}}})
   body,_:=json.Marshal(map[string]any{"success":true,"msg":"","obj":[]any{map[string]any{"id":7,"protocol":"openvpn","port":1194,"settings":string(settings)}}})
   _,_=w.Write(body)
  case "/panel/panel/api/inbounds/7/ovpn/udp":
   if r.Host!="example.com"||r.Header.Get("X-Forwarded-Host")!="example.com"{t.Errorf("public host was not forwarded: host=%q xfh=%q",r.Host,r.Header.Get("X-Forwarded-Host"))}
   w.Header().Set("Content-Type","application/x-openvpn-profile")
   _,_=w.Write([]byte("client\nremote example.com 1194 udp\nauth-user-pass\n"))
  default:http.NotFound(w,r)
  }
 }))
 defer engineServer.Close()
 t.Setenv("AMIN_PANEL_DATA",t.TempDir()+"/state.json")
 t.Setenv("AMIN_ENGINE_BASE_URL",engineServer.URL+"/panel")
 t.Setenv("AMIN_ENGINE_USERNAME","admin")
 t.Setenv("AMIN_ENGINE_PASSWORD","engine-secret")
 h:=New()
 setup:=httptest.NewRequest(http.MethodPost,"/api/v1/auth/setup",strings.NewReader(`{"username":"admin","password":"long-enough-test-password"}`))
 setupRec:=httptest.NewRecorder();h.ServeHTTP(setupRec,setup)
 if setupRec.Code!=http.StatusCreated{t.Fatalf("setup=%d %s",setupRec.Code,setupRec.Body.String())}
 cookie:="amin_session="+setupRec.Result().Cookies()[0].Value
 create:=httptest.NewRequest(http.MethodPost,"/api/v1/subscriptions",strings.NewReader(`{"name":"alice","content":"c3RhdGljLWZhbGxiYWNr","inboundId":7,"identity":"client-secret"}`))
 create.Header.Set("Cookie",cookie);create.Header.Set("X-AMIN-REQUEST","1")
 created:=httptest.NewRecorder();h.ServeHTTP(created,create)
 if created.Code!=http.StatusCreated{t.Fatalf("create=%d %s",created.Code,created.Body.String())}
 var result struct{Token string `json:"token"`};if err:=json.Unmarshal(created.Body.Bytes(),&result);err!=nil{t.Fatal(err)}
 rawReq:=httptest.NewRequest(http.MethodGet,"/sub/"+result.Token,nil);rawRec:=httptest.NewRecorder();h.ServeHTTP(rawRec,rawReq)
 if rawRec.Code!=http.StatusOK||!strings.Contains(rawRec.Body.String(),"remote example.com 1194 udp")||!strings.Contains(rawRec.Header().Get("Content-Disposition"),"amin-client.ovpn"){t.Fatalf("OpenVPN export=%d headers=%v body=%q",rawRec.Code,rawRec.Header(),rawRec.Body.String())}
 pageReq:=httptest.NewRequest(http.MethodGet,"/subscription/"+result.Token,nil);pageRec:=httptest.NewRecorder();h.ServeHTTP(pageRec,pageReq)
 if pageRec.Code!=http.StatusOK||!strings.Contains(pageRec.Body.String(),"client-secret")||!strings.Contains(pageRec.Body.String(),"remote example.com 1194 udp")||!strings.Contains(pageRec.Body.String(),"/sub/"+result.Token){t.Fatalf("OpenVPN customer page=%d %q",pageRec.Code,pageRec.Body.String())}
 enabled=false
 rawRec=httptest.NewRecorder();h.ServeHTTP(rawRec,rawReq)
 if rawRec.Code!=http.StatusNotFound{t.Fatalf("disabled OpenVPN subscription=%d %q",rawRec.Code,rawRec.Body.String())}
}
