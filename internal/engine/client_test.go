package engine

import (
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestEngineClientLoginAndList(t *testing.T){
	logged:=false
	s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		switch r.URL.Path{
		case "/panel/login":
			if err:=r.ParseForm();err!=nil{t.Fatal(err)}
			if r.Form.Get("username")!="admin"||r.Form.Get("password")!="secret"{t.Errorf("unexpected login form")}
			http.SetCookie(w,&http.Cookie{Name:"vpn-ui",Value:"session",Path:"/panel"})
			_ = json.NewEncoder(w).Encode(map[string]any{"success":true,"msg":"ok"})
			logged=true
		case "/panel/panel/api/inbounds/list":
			if !logged{w.WriteHeader(http.StatusNotFound);return}
			if _,err:=r.Cookie("vpn-ui");err!=nil{w.WriteHeader(http.StatusNotFound);return}
			_,_=w.Write([]byte(`{"success":true,"obj":[{"id":7,"protocol":"pptp"}]}`))
		default:w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer s.Close()
	t.Setenv("AMIN_ENGINE_BASE_URL",s.URL+"/panel")
	t.Setenv("AMIN_ENGINE_USERNAME","admin");t.Setenv("AMIN_ENGINE_PASSWORD","secret")
	c,err:=FromEnv();if err!=nil{t.Fatal(err)}
	rows,err:=c.ListInbounds();if err!=nil{t.Fatal(err)}
	if len(rows)!=1{t.Fatalf("expected one inbound, got %d",len(rows))}
	var row map[string]any;if err=json.Unmarshal(rows[0],&row);err!=nil{t.Fatal(err)}
	if row["protocol"]!="pptp"{t.Fatalf("unexpected row: %#v",row)}
}
func TestOnlineAndLastOnlineUseAminUIEndpoints(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/panel/login" {
			http.SetCookie(w, &http.Cookie{Name:"vpn-ui", Value:"session", Path:"/panel"})
			_, _ = w.Write([]byte("{\"success\":true}"))
			return
		}
		if _, err := r.Cookie("vpn-ui"); err != nil { w.WriteHeader(http.StatusNotFound); return }
		switch r.URL.Path {
		case "/panel/panel/api/inbounds/onlines":
			if r.Method != http.MethodPost { t.Errorf("onlines method=%s", r.Method) }
			_, _ = w.Write([]byte("{\"success\":true,\"obj\":[\"alice\",\"bob\"]}"))
		case "/panel/panel/api/inbounds/lastOnline":
			if r.Method != http.MethodPost { t.Errorf("lastOnline method=%s", r.Method) }
			_, _ = w.Write([]byte("{\"success\":true,\"obj\":{\"alice\":1730000000}}"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	t.Setenv("AMIN_ENGINE_BASE_URL", s.URL+"/panel")
	t.Setenv("AMIN_ENGINE_USERNAME", "admin")
	t.Setenv("AMIN_ENGINE_PASSWORD", "secret")
	c, err := FromEnv()
	if err != nil { t.Fatal(err) }
	online, err := c.OnlineClients()
	if err != nil { t.Fatal(err) }
	if len(online) != 2 || online[0] != "alice" { t.Fatalf("online=%v", online) }
	last, err := c.LastOnline()
	if err != nil { t.Fatal(err) }
	if last["alice"] != 1730000000 { t.Fatalf("last online=%v", last) }
}

func TestEngineProtocolAllowlistMatchesPanelCatalog(t *testing.T) {
	for _, protocol := range []string{"hysteria", "hysteria2", "tuic", "naive", "vless", "vmess", "trojan", "shadowsocks", "wireguard", "wg-c", "awg"} {
		if !validProtocol(protocol) { t.Errorf("validProtocol(%q) = false", protocol) }
	}
}

func TestAddInboundValidatesProtocolAndJSON(t *testing.T){
	c:=&Client{}
	_,err:=c.AddInbound(InboundInput{Name:"vpn",Protocol:"unknown",Port:443})
	if err==nil||!strings.Contains(err.Error(),"unsupported"){t.Fatalf("expected protocol validation, got %v",err)}
	_,err=c.AddInbound(InboundInput{Name:"vpn",Protocol:"pptp",Port:443,Settings:json.RawMessage("{")})
	if err==nil{t.Fatal("expected invalid JSON error")}
}


func TestRawL2TPMapsToEngineL2TPSettings(t *testing.T){
	s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path=="/panel/login"{http.SetCookie(w,&http.Cookie{Name:"vpn-ui",Value:"session",Path:"/panel"});_,_=w.Write([]byte(`{"success":true}`));return}
		if r.URL.Path!="/panel/panel/api/inbounds/add"{http.NotFound(w,r);return}
		if err:=r.ParseForm();err!=nil{t.Error(err)}
		if r.Form.Get("protocol")!="l2tp"{t.Errorf("protocol sent as %q",r.Form.Get("protocol"))}
		var settings map[string]any
		if err:=json.Unmarshal([]byte(r.Form.Get("settings")),&settings);err!=nil{t.Error(err)}
		if settings["allowRaw"]!=true{t.Errorf("expected allowRaw=true, got %#v",settings["allowRaw"])}
		_,_=w.Write([]byte(`{"success":true,"obj":{"id":12,"protocol":"l2tp"}}`))
	}))
	defer s.Close()
	t.Setenv("AMIN_ENGINE_BASE_URL",s.URL+"/panel");t.Setenv("AMIN_ENGINE_USERNAME","admin");t.Setenv("AMIN_ENGINE_PASSWORD","secret")
	c,err:=FromEnv();if err!=nil{t.Fatal(err)}
	_,err=c.AddInbound(InboundInput{Name:"raw-l2tp",Protocol:"l2tp-raw",Port:1701,Enabled:true})
	if err!=nil{t.Fatal(err)}
}


func TestClientLifecycleUsesRealEngineRoutes(t *testing.T){
	s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path=="/panel/login"{http.SetCookie(w,&http.Cookie{Name:"vpn-ui",Value:"session",Path:"/panel"});_,_=w.Write([]byte(`{"success":true}`));return}
		if r.URL.Path=="/panel/panel/api/inbounds/list"{
			_,_=w.Write([]byte(`{"success":true,"obj":[{"id":3,"protocol":"vless"}]}`));return
		}
		if r.URL.Path=="/panel/panel/api/clients/list"{
			if r.URL.Query().Get("page")!="1"||r.URL.Query().Get("size")!="100"{t.Errorf("unexpected list query: %s",r.URL.RawQuery)}
			_,_=w.Write([]byte(`{"success":true,"obj":{"total":0,"list":[]}}`));return
		}
		if r.URL.Path=="/panel/panel/api/inbounds/addClient"{
			if err:=r.ParseForm();err!=nil{t.Error(err)}
			if r.Form.Get("id")!="3"{t.Errorf("unexpected inbound id: %s",r.Form.Get("id"))}
			if r.Form.Get("protocol")!="vless"{t.Errorf("missing stored protocol: %s",r.Form.Get("protocol"))}
			_,_=w.Write([]byte(`{"success":true,"obj":null}`));return
		}
		if r.URL.Path=="/panel/panel/api/inbounds/updateClient/alice"{
			if err:=r.ParseForm();err!=nil{t.Error(err)}
			if r.Form.Get("id")!="3"{t.Errorf("unexpected update inbound id: %s",r.Form.Get("id"))}
			if r.Form.Get("protocol")!="vless"{t.Errorf("missing update protocol: %s",r.Form.Get("protocol"))}
			_,_=w.Write([]byte(`{"success":true,"obj":null}`));return
		}
		if r.URL.Path=="/panel/panel/api/inbounds/3/delClient/alice"{_,_=w.Write([]byte(`{"success":true,"obj":3}`));return}
		http.NotFound(w,r)
	}))
	defer s.Close()
	t.Setenv("AMIN_ENGINE_BASE_URL",s.URL+"/panel");t.Setenv("AMIN_ENGINE_USERNAME","admin");t.Setenv("AMIN_ENGINE_PASSWORD","secret")
	c,err:=FromEnv();if err!=nil{t.Fatal(err)}
	if _,err=c.ListClients(1,100);err!=nil{t.Fatal(err)}
	settings:=json.RawMessage(`{"clients":[{"id":"alice","email":"alice@example.test","enable":true}]}`)
	if _,err=c.AddClient(3,settings);err!=nil{t.Fatal(err)}
	if _,err=c.UpdateClient(3,"alice",settings);err!=nil{t.Fatal(err)}
	if _,err=c.DeleteClient(3,"alice");err!=nil{t.Fatal(err)}
}

func TestAmneziaWGMapsToAWG(t *testing.T) {
	s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path=="/panel/login"{http.SetCookie(w,&http.Cookie{Name:"vpn-ui",Value:"session",Path:"/panel"});_,_=w.Write([]byte(`{"success":true}`));return}
		if r.URL.Path!="/panel/panel/api/inbounds/add"{http.NotFound(w,r);return}
		if err:=r.ParseForm();err!=nil{t.Error(err)}
		if r.Form.Get("protocol")!="awg"{t.Errorf("engine protocol=%q, want awg",r.Form.Get("protocol"))}
		_,_=w.Write([]byte(`{"success":true,"obj":{"id":12}}`))
	}))
	defer s.Close()
	t.Setenv("AMIN_ENGINE_BASE_URL",s.URL+"/panel");t.Setenv("AMIN_ENGINE_USERNAME","admin");t.Setenv("AMIN_ENGINE_PASSWORD","secret")
	c,err:=FromEnv();if err!=nil{t.Fatal(err)}
	if _,err=c.AddInbound(InboundInput{Name:"awg-test",Protocol:"amneziawg",Port:443,Enabled:true});err!=nil{t.Fatal(err)}
}

func TestXrayWireGuardProtocolIsNotRewrittenToKernelWGC(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/panel/login" {
			http.SetCookie(w, &http.Cookie{Name: "vpn-ui", Value: "session", Path: "/panel"})
			_, _ = w.Write([]byte(`{"success":true}`))
			return
		}
		if r.URL.Path != "/panel/panel/api/inbounds/add" {
			http.NotFound(w, r)
			return
		}
		if err := r.ParseForm(); err != nil { t.Error(err) }
		if got := r.Form.Get("protocol"); got != "wireguard" {
			t.Errorf("protocol sent as %q, want Xray wireguard (not wg-c)", got)
		}
		_, _ = w.Write([]byte(`{"success":true,"obj":{"id":13}}`))
	}))
	defer s.Close()
	t.Setenv("AMIN_ENGINE_BASE_URL", s.URL+"/panel")
	t.Setenv("AMIN_ENGINE_USERNAME", "admin")
	t.Setenv("AMIN_ENGINE_PASSWORD", "secret")
	c, err := FromEnv()
	if err != nil { t.Fatal(err) }
	if _, err := c.AddInbound(InboundInput{Name:"xray-wg", Protocol:"wireguard", Port:443, Enabled:true}); err != nil {
		t.Fatal(err)
	}
}


func TestEngineClientDoesNotFollowLoginRedirects(t *testing.T) {
	var redirected atomic.Bool
	external:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){redirected.Store(true);w.WriteHeader(http.StatusOK)}))
	defer external.Close()
	engineServer:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path=="/panel/login" { http.Redirect(w,r,external.URL+"/capture",http.StatusFound);return }
		http.NotFound(w,r)
	}))
	defer engineServer.Close()
	t.Setenv("AMIN_ENGINE_BASE_URL",engineServer.URL+"/panel")
	t.Setenv("AMIN_ENGINE_USERNAME","admin")
	t.Setenv("AMIN_ENGINE_PASSWORD","secret")
	c,err:=FromEnv();if err!=nil{t.Fatal(err)}
	if _,err=c.ListInbounds();err==nil{t.Fatal("expected redirected login to fail")}
	if redirected.Load(){t.Fatal("engine login redirect was followed to an external host")}
}


func TestHysteria2AliasMapsToAminUIHysteriaV2(t *testing.T) {
	s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path=="/panel/login"{http.SetCookie(w,&http.Cookie{Name:"vpn-ui",Value:"session",Path:"/panel"});_,_=w.Write([]byte(`{"success":true}`));return}
		if r.URL.Path!="/panel/panel/api/inbounds/add"{http.NotFound(w,r);return}
		if err:=r.ParseForm();err!=nil{t.Error(err)}
		if got:=r.Form.Get("protocol");got!="hysteria"{t.Errorf("engine protocol=%q, want hysteria",got)}
		var settings map[string]any
		if err:=json.Unmarshal([]byte(r.Form.Get("settings")),&settings);err!=nil{t.Fatal(err)}
		if settings["version"]!=float64(2){t.Errorf("Hysteria version=%#v, want 2",settings["version"])}
		if clients,ok:=settings["clients"].([]any);!ok||len(clients)!=0{t.Errorf("default clients=%#v",settings["clients"])}
		_,_=w.Write([]byte(`{"success":true,"obj":{"id":14}}`))
	}))
	defer s.Close()
	t.Setenv("AMIN_ENGINE_BASE_URL",s.URL+"/panel");t.Setenv("AMIN_ENGINE_USERNAME","admin");t.Setenv("AMIN_ENGINE_PASSWORD","secret")
	c,err:=FromEnv();if err!=nil{t.Fatal(err)}
	if _,err=c.AddInbound(InboundInput{Name:"hysteria2",Protocol:"hysteria2",Port:443,Enabled:true});err!=nil{t.Fatal(err)}
}


func TestUpdateInboundUsesAminUIUpdateRouteAndPreservesTypedFields(t *testing.T) {
	s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path=="/panel/login"{http.SetCookie(w,&http.Cookie{Name:"vpn-ui",Value:"session",Path:"/panel"});_,_=w.Write([]byte(`{"success":true}`));return}
		if r.URL.Path=="/panel/panel/api/inbounds/list"{_,_=w.Write([]byte(`{"success":true,"obj":[{"id":17,"protocol":"vless"}]}`));return}
		if r.URL.Path!="/panel/panel/api/inbounds/update/17"{http.NotFound(w,r);return}
		if r.Method!=http.MethodPost{t.Errorf("method=%s",r.Method)}
		if err:=r.ParseForm();err!=nil{t.Fatal(err)}
		if r.Form.Get("id")!="17"||r.Form.Get("remark")!="edited-vless"||r.Form.Get("enable")!="true"||r.Form.Get("protocol")!="vless"||r.Form.Get("port")!="8443"{
			t.Errorf("unexpected update form: %#v",r.Form)
		}
		var settings map[string]any
		if err:=json.Unmarshal([]byte(r.Form.Get("settings")),&settings);err!=nil{t.Fatal(err)}
		if settings["decryption"]!="none"{t.Errorf("settings=%#v",settings)}
		_,_=w.Write([]byte(`{"success":true,"obj":{"id":17,"remark":"edited-vless"}}`))
	}))
	defer s.Close()
	t.Setenv("AMIN_ENGINE_BASE_URL",s.URL+"/panel");t.Setenv("AMIN_ENGINE_USERNAME","admin");t.Setenv("AMIN_ENGINE_PASSWORD","secret")
	c,err:=FromEnv();if err!=nil{t.Fatal(err)}
	out,err:=c.UpdateInbound(17,InboundInput{Name:"edited-vless",Protocol:"vless",Port:8443,Enabled:true,Settings:json.RawMessage(`{"clients":[],"decryption":"none"}`),StreamSettings:json.RawMessage(`{}`),Sniffing:json.RawMessage(`{}`)})
	if err!=nil{t.Fatal(err)}
	if !strings.Contains(string(out),"edited-vless"){t.Fatalf("unexpected update response: %s",out)}
}


func TestUpdateInboundRejectsProtocolMigration(t *testing.T) {
	s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path=="/panel/login"{http.SetCookie(w,&http.Cookie{Name:"vpn-ui",Value:"session",Path:"/panel"});_,_=w.Write([]byte(`{"success":true}`));return}
		if r.URL.Path=="/panel/panel/api/inbounds/list"{_,_=w.Write([]byte(`{"success":true,"obj":[{"id":17,"protocol":"vless"}]}`));return}
		t.Errorf("unexpected engine mutation request: %s",r.URL.Path)
		http.NotFound(w,r)
	}))
	defer s.Close()
	t.Setenv("AMIN_ENGINE_BASE_URL",s.URL+"/panel");t.Setenv("AMIN_ENGINE_USERNAME","admin");t.Setenv("AMIN_ENGINE_PASSWORD","secret")
	c,err:=FromEnv();if err!=nil{t.Fatal(err)}
	_,err=c.UpdateInbound(17,InboundInput{Name:"changed",Protocol:"trojan",Port:443,Settings:json.RawMessage(`{"clients":[]}`)})
	if err==nil||!strings.Contains(err.Error(),"cannot be changed"){t.Fatalf("expected protocol migration guard, got %v",err)}
}

func TestEnsureWireGuardSettingsMintsValidX25519Keypair(t *testing.T) {
 raw,err:=ensureWireGuardSettings(json.RawMessage(`{}`));if err!=nil{t.Fatal(err)}
 var settings map[string]any;if err:=json.Unmarshal(raw,&settings);err!=nil{t.Fatal(err)}
 privateRaw,err:=base64.StdEncoding.DecodeString(settings["secretKey"].(string));if err!=nil||len(privateRaw)!=32{t.Fatalf("invalid private key: len=%d err=%v",len(privateRaw),err)}
 publicRaw,err:=base64.StdEncoding.DecodeString(settings["pubKey"].(string));if err!=nil||len(publicRaw)!=32{t.Fatalf("invalid public key: len=%d err=%v",len(publicRaw),err)}
 private,err:=ecdh.X25519().NewPrivateKey(privateRaw);if err!=nil{t.Fatal(err)}
 if !strings.EqualFold(base64.StdEncoding.EncodeToString(private.PublicKey().Bytes()),settings["pubKey"].(string)){t.Fatal("public key does not match private key")}
 if settings["clientNetwork"]!="10.10.0.0/24"||settings["mtu"]!=float64(1420){t.Fatalf("missing WireGuard defaults: %#v",settings)}
}

func TestProtocolCertificateGeneratorsUseAminUIEndpoints(t *testing.T) {
 paths:=map[string]bool{"/panel/panel/api/inbounds/generate-openvpn-certs":false,"/panel/panel/api/inbounds/generate-ocserv-cert":false,"/panel/panel/api/inbounds/generate-sstp-cert":false,"/panel/panel/api/inbounds/generate-ikev2-cert":false}
 s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){if r.URL.Path=="/panel/login"{http.SetCookie(w,&http.Cookie{Name:"vpn-ui",Value:"session",Path:"/panel"});_,_=w.Write([]byte("{\"success\":true}"));return};if _,ok:=paths[r.URL.Path];ok{if r.Method!=http.MethodPost{t.Errorf("%s method=%s",r.URL.Path,r.Method)};paths[r.URL.Path]=true;_,_=w.Write([]byte("{\"success\":true,\"obj\":{\"certificate\":\"cert\",\"key\":\"key\"}}"));return};http.NotFound(w,r)}))
 defer s.Close();t.Setenv("AMIN_ENGINE_BASE_URL",s.URL+"/panel");t.Setenv("AMIN_ENGINE_USERNAME","admin");t.Setenv("AMIN_ENGINE_PASSWORD","secret")
 c,err:=FromEnv();if err!=nil{t.Fatal(err)}
 calls:=[]func()(json.RawMessage,error){c.GenerateOpenVPNCertificates,c.GenerateOpenConnectCertificate,c.GenerateSSTPCertificate,c.GenerateIKEv2Certificate}
 for _,call:=range calls{if _,err:=call();err!=nil{t.Fatal(err)}}
 for path,seen:=range paths{if !seen{t.Errorf("certificate endpoint was not called: %s",path)}}
}

func TestAddInboundSupportsAminUINativeAndXrayProtocols(t *testing.T) {
 type observed struct{protocol string;settings map[string]any}
 got:=make([]observed,0,22)
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.Header().Set("Content-Type","application/json");if r.URL.Path=="/panel/login"{http.SetCookie(w,&http.Cookie{Name:"vpn-ui",Value:"session",Path:"/panel"});_,_=w.Write([]byte("{\"success\":true}"));return};if r.URL.Path!="/panel/panel/api/inbounds/add"{http.NotFound(w,r);return};if err:=r.ParseForm();err!=nil{t.Error(err)};var settings map[string]any;if err:=json.Unmarshal([]byte(r.Form.Get("settings")),&settings);err!=nil{t.Error(err)};got=append(got,observed{r.Form.Get("protocol"),settings});_,_=w.Write([]byte("{\"success\":true,\"obj\":null}"))}))
 defer server.Close();t.Setenv("AMIN_ENGINE_BASE_URL",server.URL+"/panel");t.Setenv("AMIN_ENGINE_USERNAME","admin");t.Setenv("AMIN_ENGINE_PASSWORD","secret")
 client,err:=FromEnv();if err!=nil{t.Fatal(err)}
 protocols:=[]struct{input,expected string}{{"pptp","pptp"},{"l2tp","l2tp"},{"l2tp-raw","l2tp"},{"openvpn","openvpn"},{"openconnect","openconnect"},{"sstp","sstp"},{"ikev2","ikev2"},{"wg-c","wg-c"},{"amneziawg","awg"},{"gre","gre"},{"mtproto","mtproto"},{"ssh","ssh"},{"wireguard","wireguard"},{"vless","vless"},{"vmess","vmess"},{"trojan","trojan"},{"shadowsocks","shadowsocks"},{"anytls","anytls"},{"tuic","tuic"},{"naive","naive"},{"hysteria","hysteria"},{"hysteria2","hysteria"}}
 for _,p:=range protocols{settings:=json.RawMessage(`{}`);if p.input=="l2tp-raw"{settings=json.RawMessage(`{"ipsecEnable":false}`)};if p.input=="hysteria2"{settings=json.RawMessage(`{"version":2}`)};if _,err:=client.AddInbound(InboundInput{Protocol:p.input,Name:"test-"+p.input,Port:443,Settings:settings});err!=nil{t.Fatalf("%s: %v",p.input,err)}}
 if len(got)!=len(protocols){t.Fatalf("received %d creates, want %d",len(got),len(protocols))}
 for i,p:=range protocols{if got[i].protocol!=p.expected{t.Errorf("%s mapped to %s, want %s",p.input,got[i].protocol,p.expected)}}
 for i,p:=range protocols{if p.input=="wireguard"{secret,ok:=got[i].settings["secretKey"].(string);if !ok||secret==""{t.Fatal("WireGuard server private key was not generated")};pub,ok:=got[i].settings["pubKey"].(string);if !ok||pub==""{t.Fatal("WireGuard server public key was not generated")}};if p.input=="l2tp-raw"&&got[i].settings["allowRaw"]!=true{t.Fatal("L2TP RAW flag was not set")};if p.input=="hysteria2"&&got[i].settings["version"]!=float64(2){t.Fatal("Hysteria 2 version was not preserved")}}
}

func TestNativeClientConfigExportRoutesForwardPublicHost(t *testing.T) {
 paths:=map[string]bool{
  "/panel/panel/api/inbounds/9/ovpn/udp":false,
  "/panel/panel/api/inbounds/9/wgc-configs":false,
  "/panel/panel/api/inbounds/9/wgxray-configs":false,
  "/panel/panel/api/inbounds/9/awg-configs":false,
  "/panel/panel/api/inbounds/9/gre-configs":false,
  "/panel/panel/api/inbounds/9/ssh-configs":false,
  "/panel/panel/api/inbounds/9/ikev2-remote-id":false,
 }
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if _,ok:=paths[r.URL.Path];!ok{http.NotFound(w,r);return}
  if r.Host!="vpn.example.com"||r.Header.Get("X-Forwarded-Host")!="vpn.example.com"||r.Header.Get("X-Forwarded-Proto")!="https"{t.Errorf("public host headers missing for %s: Host=%q XFH=%q XFP=%q",r.URL.Path,r.Host,r.Header.Get("X-Forwarded-Host"),r.Header.Get("X-Forwarded-Proto"))}
  if strings.Contains(r.URL.Path,"-configs")&&r.URL.Query().Get("email")!="alice@example.com"{t.Errorf("email query missing: %s",r.URL.String())}
  paths[r.URL.Path]=true
  if strings.HasSuffix(r.URL.Path,"/ovpn/udp"){w.Header().Set("Content-Type","application/x-openvpn-profile");_,_=w.Write([]byte("client\nremote vpn.example.com 1194 udp\n"));return}
  _,_=w.Write([]byte("{\"success\":true,\"obj\":[{\"config\":\"sample\"}]}"))
 }))
 defer server.Close();t.Setenv("AMIN_ENGINE_BASE_URL",server.URL+"/panel");t.Setenv("AMIN_ENGINE_USERNAME","admin");t.Setenv("AMIN_ENGINE_PASSWORD","secret")
 c,err:=FromEnv();if err!=nil{t.Fatal(err)}
 if raw,err:=c.GetOpenVPNConfig(9,"udp","vpn.example.com");err!=nil||!strings.Contains(string(raw),"remote vpn.example.com"){t.Fatalf("OpenVPN export=%q err=%v",raw,err)}
 calls:=[]func()(json.RawMessage,error){
  func()(json.RawMessage,error){return c.GetWGCConfigs(9,"alice@example.com","vpn.example.com")},
  func()(json.RawMessage,error){return c.GetWireguardXrayConfigs(9,"alice@example.com","vpn.example.com")},
  func()(json.RawMessage,error){return c.GetAWGConfigs(9,"alice@example.com","vpn.example.com")},
  func()(json.RawMessage,error){return c.GetGREConfigs(9,"alice@example.com","vpn.example.com")},
  func()(json.RawMessage,error){return c.GetSSHConfigs(9,"alice@example.com","vpn.example.com")},
  func()(json.RawMessage,error){return c.GetIKEv2RemoteID(9,"vpn.example.com")},
 }
 for _,call:=range calls{if _,err:=call();err!=nil{t.Fatal(err)}}
 for path,seen:=range paths{if !seen{t.Errorf("native export endpoint was not called: %s",path)}}
}
