package engine

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

var ErrNotConfigured = errors.New("VPN engine is not configured")

type Client struct {
	base *url.URL
	username, password string
	http *http.Client
	mu sync.Mutex
}

func FromEnv() (*Client,error) {
	raw:=strings.TrimRight(strings.TrimSpace(os.Getenv("AMIN_ENGINE_BASE_URL")),"/")
	user:=os.Getenv("AMIN_ENGINE_USERNAME")
	pass:=os.Getenv("AMIN_ENGINE_PASSWORD")
	if raw==""||user==""||pass=="" { return nil,ErrNotConfigured }
	u,err:=url.Parse(raw);if err!=nil||u.Scheme==""||u.Host=="" { return nil,fmt.Errorf("invalid AMIN_ENGINE_BASE_URL") }
	if u.Scheme!="http"&&u.Scheme!="https" { return nil,fmt.Errorf("engine URL must use http or https") }
	if u.Scheme=="http"&&!isLoopbackHost(u.Hostname()) { return nil,fmt.Errorf("plain HTTP engine connections must use loopback") }
	jar,_:=cookiejar.New(nil)
	return &Client{base:u,username:user,password:pass,http:&http.Client{Jar:jar,Timeout:15*time.Second,CheckRedirect:func(_ *http.Request,_ []*http.Request)error{return http.ErrUseLastResponse}}},nil
}
func isLoopbackHost(host string)bool{if host=="localhost"{return true};ip:=netParseIP(host);return ip!=nil&&ip.IsLoopback()}
func netParseIP(s string) net.IP { return net.ParseIP(s) }
func (c *Client) endpoint(path string)string{return strings.TrimRight(c.base.String(),"/")+path}
func (c *Client) loginLocked()error{
	form:=url.Values{"username":{c.username},"password":{c.password}}
	req,err:=http.NewRequest(http.MethodPost,c.endpoint("/login"),strings.NewReader(form.Encode()));if err!=nil{return err}
	req.Header.Set("Content-Type","application/x-www-form-urlencoded");req.Header.Set("X-Requested-With","XMLHttpRequest")
	resp,err:=c.http.Do(req);if err!=nil{return err};defer resp.Body.Close()
	var out struct{Success bool `json:"success"`;Msg string `json:"msg"`}
	if err=json.NewDecoder(io.LimitReader(resp.Body,1<<20)).Decode(&out);err!=nil{return fmt.Errorf("engine login returned invalid response: %w",err)}
	if resp.StatusCode!=http.StatusOK||!out.Success{return fmt.Errorf("engine login failed: %s",out.Msg)}
	return nil
}
type envelope struct{Success bool `json:"success"`;Msg string `json:"msg"`;Obj json.RawMessage `json:"obj"`}
func (c *Client) request(method,path string,form url.Values)(json.RawMessage,error){return c.requestWithHeaders(method,path,form,nil)}
func (c *Client) requestWithHeaders(method,path string,form url.Values,headers http.Header)(json.RawMessage,error){
	c.mu.Lock();defer c.mu.Unlock()
	do:=func()(envelope,int,error){
		var body io.Reader;if form!=nil{body=strings.NewReader(form.Encode())}
		req,err:=http.NewRequest(method,c.endpoint(path),body);if err!=nil{return envelope{},0,err}
		req.Header.Set("X-Requested-With","XMLHttpRequest");if form!=nil{req.Header.Set("Content-Type","application/x-www-form-urlencoded")};if host:=headers.Get("X-Forwarded-Host");host!=""{req.Host=host}
		for key,values:=range headers{for _,value:=range values{req.Header.Add(key,value)}}
		resp,err:=c.http.Do(req);if err!=nil{return envelope{},0,err};defer resp.Body.Close()
		var out envelope;if resp.StatusCode==http.StatusUnauthorized||resp.StatusCode==http.StatusNotFound{return out,resp.StatusCode,nil}
		err=json.NewDecoder(io.LimitReader(resp.Body,4<<20)).Decode(&out);return out,resp.StatusCode,err
	}
	out,status,err:=do();if err!=nil{return nil,fmt.Errorf("engine API response: %w",err)}
	if status==http.StatusUnauthorized||status==http.StatusNotFound{if err=c.loginLocked();err!=nil{return nil,err};out,status,err=do();if err!=nil{return nil,err}}
	if status<200||status>=300{return nil,fmt.Errorf("engine API HTTP %d",status)};if !out.Success{return nil,fmt.Errorf("engine rejected operation: %s",out.Msg)};return out.Obj,nil
}
func (c *Client) requestRaw(method,path string,headers http.Header)([]byte,error){
	c.mu.Lock();defer c.mu.Unlock()
	do:=func()([]byte,int,error){req,err:=http.NewRequest(method,c.endpoint(path),nil);if err!=nil{return nil,0,err};req.Header.Set("X-Requested-With","XMLHttpRequest");if host:=headers.Get("X-Forwarded-Host");host!=""{req.Host=host};for key,values:=range headers{for _,value:=range values{req.Header.Add(key,value)}};resp,err:=c.http.Do(req);if err!=nil{return nil,0,err};defer resp.Body.Close();body,err:=io.ReadAll(io.LimitReader(resp.Body,8<<20));return body,resp.StatusCode,err}
	body,status,err:=do();if err!=nil{return nil,fmt.Errorf("engine raw API response: %w",err)}
	if status==http.StatusUnauthorized||status==http.StatusNotFound{if err=c.loginLocked();err!=nil{return nil,err};body,status,err=do();if err!=nil{return nil,err}}
	if status<200||status>=300{return nil,fmt.Errorf("engine raw API HTTP %d: %s",status,string(body))};return body,nil
}
func forwardedHostHeaders(host string)http.Header{h:=http.Header{};if strings.TrimSpace(host)!=""{h.Set("X-Forwarded-Host",host);h.Set("X-Forwarded-Proto","https")};return h}

func (c *Client) GetOpenVPNConfig(inboundID int,proto,host string)([]byte,error){if proto!="udp"&&proto!="tcp"{return nil,errors.New("OpenVPN transport must be udp or tcp")};return c.requestRaw(http.MethodGet,fmt.Sprintf("/panel/api/inbounds/%d/ovpn/%s",inboundID,proto),forwardedHostHeaders(host))}
func (c *Client) getClientConfigs(inboundID int,route,email,host string)(json.RawMessage,error){path:=fmt.Sprintf("/panel/api/inbounds/%d/%s?%s",inboundID,route,url.Values{"email":{email}}.Encode());return c.requestWithHeaders(http.MethodGet,path,nil,forwardedHostHeaders(host))}
func (c *Client) GetWGCConfigs(inboundID int,email,host string)(json.RawMessage,error){return c.getClientConfigs(inboundID,"wgc-configs",email,host)}
func (c *Client) GetWireguardXrayConfigs(inboundID int,email,host string)(json.RawMessage,error){return c.getClientConfigs(inboundID,"wgxray-configs",email,host)}
func (c *Client) GetAWGConfigs(inboundID int,email,host string)(json.RawMessage,error){return c.getClientConfigs(inboundID,"awg-configs",email,host)}
func (c *Client) GetGREConfigs(inboundID int,email,host string)(json.RawMessage,error){return c.getClientConfigs(inboundID,"gre-configs",email,host)}
func (c *Client) GetSSHConfigs(inboundID int,email,host string)(json.RawMessage,error){return c.getClientConfigs(inboundID,"ssh-configs",email,host)}
func (c *Client) GetIKEv2RemoteID(inboundID int,host string)(json.RawMessage,error){return c.requestWithHeaders(http.MethodGet,fmt.Sprintf("/panel/api/inbounds/%d/ikev2-remote-id",inboundID),nil,forwardedHostHeaders(host))}
func (c *Client) GenerateOpenVPNCertificates() (json.RawMessage,error) {
	return c.request(http.MethodPost,"/panel/api/inbounds/generate-openvpn-certs",url.Values{})
}
func (c *Client) GenerateOpenConnectCertificate()(json.RawMessage,error){return c.request(http.MethodPost,"/panel/api/inbounds/generate-ocserv-cert",url.Values{})}
func (c *Client) GenerateSSTPCertificate()(json.RawMessage,error){return c.request(http.MethodPost,"/panel/api/inbounds/generate-sstp-cert",url.Values{})}
func (c *Client) GenerateIKEv2Certificate()(json.RawMessage,error){return c.request(http.MethodPost,"/panel/api/inbounds/generate-ikev2-cert",url.Values{})}

func (c *Client) ListInbounds()([]json.RawMessage,error){
	raw,err:=c.request(http.MethodGet,"/panel/api/inbounds/list",nil);if err!=nil{return nil,err}
	var rows []json.RawMessage;if len(raw)==0||string(raw)=="null"{return []json.RawMessage{},nil}
	if err=json.Unmarshal(raw,&rows);err!=nil{return nil,fmt.Errorf("decode engine inbounds: %w",err)}
	return rows,nil
}
type InboundInput struct{
	Name string `json:"name"`
	Protocol string `json:"protocol"`
	Port int `json:"port"`
	Listen string `json:"listen"`
	Enabled bool `json:"enabled"`
	Settings json.RawMessage `json:"settings"`
	StreamSettings json.RawMessage `json:"streamSettings"`
	Sniffing json.RawMessage `json:"sniffing"`
}
func ensureWireGuardSettings(raw json.RawMessage)(json.RawMessage,error){
	settings:=map[string]any{};if len(raw)>0{if err:=json.Unmarshal(raw,&settings);err!=nil{return nil,errors.New("WireGuard settings must be valid JSON")}}
	if settings==nil{settings=map[string]any{}}
	secret,_:=settings["secretKey"].(string)
	var private *ecdh.PrivateKey
	if strings.TrimSpace(secret)==""{var err error;private,err=ecdh.X25519().GenerateKey(rand.Reader);if err!=nil{return nil,err};secret=base64.StdEncoding.EncodeToString(private.Bytes());settings["secretKey"]=secret}else{rawKey,err:=base64.StdEncoding.DecodeString(secret);if err!=nil||len(rawKey)!=32{return nil,errors.New("WireGuard secretKey must be a base64-encoded 32-byte X25519 private key")};private,err=ecdh.X25519().NewPrivateKey(rawKey);if err!=nil{return nil,errors.New("invalid WireGuard X25519 private key")}}
	derivedPublic:=base64.StdEncoding.EncodeToString(private.PublicKey().Bytes());if supplied,ok:=settings["pubKey"].(string);ok&&supplied!=""&&supplied!=derivedPublic{return nil,errors.New("WireGuard pubKey does not match secretKey")};settings["pubKey"]=derivedPublic
	if _,ok:=settings["mtu"];!ok{settings["mtu"]=1420};if _,ok:=settings["peers"];!ok{settings["peers"]=[]any{}};if _,ok:=settings["clients"];!ok{settings["clients"]=[]any{}};if _,ok:=settings["clientNetwork"];!ok{settings["clientNetwork"]="10.10.0.0/24"};if _,ok:=settings["userLimit"];!ok{settings["userLimit"]=10};if _,ok:=settings["noKernelTun"];!ok{settings["noKernelTun"]=false}
	return json.Marshal(settings)
}
func (c *Client) AddInbound(in InboundInput)(json.RawMessage,error){
	if len(strings.TrimSpace(in.Name))<2||in.Port<1||in.Port>65535{return nil,errors.New("invalid inbound name or port")}
	if !validProtocol(in.Protocol){return nil,errors.New("unsupported protocol")}
	if len(in.Settings)==0{in.Settings=json.RawMessage("{}")}
	if in.Protocol=="l2tp-raw"||in.Protocol=="l2tp-ipsec"{
		var settings map[string]any
		if len(in.Settings)>0{if err:=json.Unmarshal(in.Settings,&settings);err!=nil{return nil,errors.New("settings must be valid JSON")}}
		if settings==nil{settings=map[string]any{}}
		settings["allowRaw"]=in.Protocol=="l2tp-raw"
		in.Protocol="l2tp"
		in.Settings,_=json.Marshal(settings)
	}
	if in.Protocol=="wireguard"{var err error;in.Settings,err=ensureWireGuardSettings(in.Settings);if err!=nil{return nil,err}}
	if in.Protocol=="amneziawg"{in.Protocol="awg"}
	if in.Protocol=="hysteria2"{in.Protocol="hysteria"}
	if in.Protocol=="hysteria"{
		var settings map[string]any
		if err:=json.Unmarshal(in.Settings,&settings);err!=nil{return nil,errors.New("settings must be valid JSON")}
		if settings==nil{settings=map[string]any{}}
		if _,ok:=settings["version"];!ok{settings["version"]=2}
		if _,ok:=settings["clients"];!ok{settings["clients"]=[]any{}}
		in.Settings,_=json.Marshal(settings)
	}
	if len(in.StreamSettings)==0{in.StreamSettings=json.RawMessage("{}")}
	if len(in.Sniffing)==0{in.Sniffing=json.RawMessage("{}")}
	for _,b:=range [][]byte{in.Settings,in.StreamSettings,in.Sniffing}{if !json.Valid(b){return nil,errors.New("settings must be valid JSON")}}
	form:=url.Values{}
	form.Set("remark",in.Name);form.Set("enable",strconv.FormatBool(in.Enabled));form.Set("listen",in.Listen);form.Set("port",strconv.Itoa(in.Port));form.Set("protocol",in.Protocol)
	form.Set("settings",string(in.Settings));form.Set("streamSettings",string(in.StreamSettings));form.Set("sniffing",string(in.Sniffing))
	return c.request(http.MethodPost,"/panel/api/inbounds/add",form)
}
func canonicalEngineProtocol(protocol string) string {
	switch protocol {
	case "l2tp-raw","l2tp-ipsec": return "l2tp"
	case "amneziawg": return "awg"
	case "hysteria2": return "hysteria"
	default: return protocol
	}
}

func (c *Client) UpdateInbound(id int, in InboundInput) (json.RawMessage,error) {
	if id<=0{return nil,errors.New("invalid inbound id")}
	if len(strings.TrimSpace(in.Name))<2||in.Port<1||in.Port>65535{return nil,errors.New("invalid inbound name or port")}
	if !validProtocol(in.Protocol){return nil,errors.New("unsupported protocol")}
	rows,err:=c.ListInbounds();if err!=nil{return nil,err}
	currentProtocol:=""
	for _,raw:=range rows{var current struct{ID int `json:"id"`;Protocol string `json:"protocol"`};if json.Unmarshal(raw,&current)==nil&&current.ID==id{currentProtocol=current.Protocol;break}}
	if currentProtocol==""{return nil,fmt.Errorf("inbound %d was not found on the VPN engine",id)}
	if canonicalEngineProtocol(currentProtocol)!=canonicalEngineProtocol(in.Protocol){return nil,errors.New("an inbound protocol cannot be changed in place; delete and recreate it")}
	if len(in.Settings)==0{in.Settings=json.RawMessage("{}")}
	if in.Protocol=="l2tp-raw"||in.Protocol=="l2tp-ipsec"{
		var settings map[string]any
		if err:=json.Unmarshal(in.Settings,&settings);err!=nil{return nil,errors.New("settings must be valid JSON")}
		if settings==nil{settings=map[string]any{}}
		settings["allowRaw"]=in.Protocol=="l2tp-raw"
		in.Protocol="l2tp"
		in.Settings,_=json.Marshal(settings)
	}
	if in.Protocol=="amneziawg"{in.Protocol="awg"}
	if in.Protocol=="hysteria2"{in.Protocol="hysteria"}
	if in.Protocol=="hysteria"{
		var settings map[string]any
		if err:=json.Unmarshal(in.Settings,&settings);err!=nil{return nil,errors.New("settings must be valid JSON")}
		if settings==nil{settings=map[string]any{}}
		if _,ok:=settings["version"];!ok{settings["version"]=2}
		if _,ok:=settings["clients"];!ok{settings["clients"]=[]any{}}
		in.Settings,_=json.Marshal(settings)
	}
	if len(in.StreamSettings)==0{in.StreamSettings=json.RawMessage("{}")}
	if len(in.Sniffing)==0{in.Sniffing=json.RawMessage("{}")}
	for _,b:=range [][]byte{in.Settings,in.StreamSettings,in.Sniffing}{if !json.Valid(b){return nil,errors.New("settings must be valid JSON")}}
	form:=url.Values{}
	form.Set("id",strconv.Itoa(id));form.Set("remark",in.Name);form.Set("enable",strconv.FormatBool(in.Enabled))
	form.Set("listen",in.Listen);form.Set("port",strconv.Itoa(in.Port));form.Set("protocol",in.Protocol)
	form.Set("settings",string(in.Settings));form.Set("streamSettings",string(in.StreamSettings));form.Set("sniffing",string(in.Sniffing))
	return c.request(http.MethodPost,fmt.Sprintf("/panel/api/inbounds/update/%d",id),form)
}

func (c *Client) OnlineClients() ([]string, error) {
	raw, err := c.request(http.MethodPost, "/panel/api/inbounds/onlines", url.Values{})
	if err != nil { return nil, err }
	var emails []string
	if len(raw) == 0 || string(raw) == "null" { return []string{}, nil }
	if err := json.Unmarshal(raw, &emails); err != nil { return nil, fmt.Errorf("decode engine online clients: %w", err) }
	return emails, nil
}

func (c *Client) LastOnline() (map[string]int64, error) {
	raw, err := c.request(http.MethodPost, "/panel/api/inbounds/lastOnline", url.Values{})
	if err != nil { return nil, err }
	var timestamps map[string]int64
	if len(raw) == 0 || string(raw) == "null" { return map[string]int64{}, nil }
	if err := json.Unmarshal(raw, &timestamps); err != nil { return nil, fmt.Errorf("decode engine last-online data: %w", err) }
	return timestamps, nil
}

func (c *Client) ListClients(page,size int)(json.RawMessage,error){
	if page<1{page=1};if size<1||size>200{size=100}
	return c.request(http.MethodGet,fmt.Sprintf("/panel/api/clients/list?page=%d&size=%d",page,size),nil)
}
func (c *Client) inboundProtocol(inboundID int) (string, error) {
	if inboundID <= 0 { return "", errors.New("invalid inbound id") }
	rows, err := c.ListInbounds()
	if err != nil { return "", err }
	for _, raw := range rows {
		var inbound struct { ID int `json:"id"`; Protocol string `json:"protocol"` }
		if json.Unmarshal(raw, &inbound) == nil && inbound.ID == inboundID && inbound.Protocol != "" {
			return inbound.Protocol, nil
		}
	}
	return "", fmt.Errorf("inbound %d was not found on the VPN engine", inboundID)
}

func (c *Client) AddClient(inboundID int, settings json.RawMessage) (json.RawMessage, error) {
	if !json.Valid(settings) { return nil, errors.New("client settings must be valid JSON") }
	var obj map[string]any
	if err := json.Unmarshal(settings, &obj); err != nil { return nil, err }
	clients, ok := obj["clients"].([]any)
	if !ok || len(clients) == 0 { return nil, errors.New("settings must contain a non-empty clients array") }
	protocol, err := c.inboundProtocol(inboundID)
	if err != nil { return nil, err }
	form := url.Values{}
	form.Set("id", strconv.Itoa(inboundID))
	form.Set("protocol", protocol)
	form.Set("settings", string(settings))
	return c.request(http.MethodPost, "/panel/api/inbounds/addClient", form)
}

func (c *Client) UpdateClient(inboundID int, clientID string, settings json.RawMessage) (json.RawMessage, error) {
	if inboundID <= 0 || strings.TrimSpace(clientID) == "" || strings.Contains(clientID, "/") {
		return nil, errors.New("invalid client identity")
	}
	if !json.Valid(settings) { return nil, errors.New("client settings must be valid JSON") }
	var obj map[string]any
	if err := json.Unmarshal(settings, &obj); err != nil { return nil, err }
	clients, ok := obj["clients"].([]any)
	if !ok || len(clients) != 1 { return nil, errors.New("settings must contain exactly one client") }
	protocol, err := c.inboundProtocol(inboundID)
	if err != nil { return nil, err }
	form := url.Values{}
	form.Set("id", strconv.Itoa(inboundID))
	form.Set("protocol", protocol)
	form.Set("settings", string(settings))
	return c.request(http.MethodPost, "/panel/api/inbounds/updateClient/"+url.PathEscape(clientID), form)
}

func (c *Client) DeleteClient(inboundID int,clientID string)(json.RawMessage,error){
	if inboundID<=0||strings.TrimSpace(clientID)==""||strings.Contains(clientID,"/"){return nil,errors.New("invalid client identity")}
	form:=url.Values{}
	return c.request(http.MethodPost,"/panel/api/inbounds/"+strconv.Itoa(inboundID)+"/delClient/"+url.PathEscape(clientID),form)
}
func (c *Client) DeleteInbound(id int)(json.RawMessage,error){
	if id<=0{return nil,errors.New("invalid inbound id")}
	return c.request(http.MethodPost,fmt.Sprintf("/panel/api/inbounds/del/%d",id),url.Values{})
}
func validProtocol(p string)bool{switch p{case "l2tp","l2tp-raw","l2tp-ipsec","wireguard","amneziawg","pptp","openvpn","openconnect","sstp","ikev2","wg-c","awg","gre","mtproto","ssh","vless","vmess","trojan","shadowsocks","anytls","tuic","naive","hysteria","hysteria2":return true};return false}
