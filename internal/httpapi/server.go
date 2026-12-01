package httpapi

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/amiinnoriizade-lang/amin-panel/internal/store"
	"github.com/amiinnoriizade-lang/amin-panel/internal/agent"
	"github.com/amiinnoriizade-lang/amin-panel/internal/engine"
)

type response map[string]any

var Version = "0.2.0"

func New() http.Handler {
	dataPath:=os.Getenv("AMIN_PANEL_DATA")
	if dataPath==""{dataPath="/var/lib/amin-panel/state.json"}
	db,err:=store.Open(dataPath);if err!=nil{panic(err)}
	vault,err:=agent.NewVault(dataPath);if err!=nil{panic(err)}
	auth:=newAuth(db)
	mux:=http.NewServeMux()
	// Public subscription endpoint: tokens are high-entropy capabilities and only expose one client's config.
	mux.HandleFunc("GET /sub/{token}",func(w http.ResponseWriter,r *http.Request){
	 token:=r.PathValue("token");if len(token)!=48{http.NotFound(w,r);return}
	 var sub *store.Subscription
	 for _,candidate:=range db.Snapshot().Subscriptions{if candidate.Token==token{copy:=candidate;sub=&copy;break}}
	 if sub==nil||sub.Content==""{http.NotFound(w,r);return}
	 var liveInbound,liveClient map[string]any
	 if sub.InboundID>0&&sub.Identity!=""{
	  ec,err:=engine.FromEnv();if err!=nil{http.Error(w,"subscription temporarily unavailable",http.StatusServiceUnavailable);return}
	  inbound,client,err:=findSubscriptionClient(ec,sub.InboundID,sub.Identity);if err!=nil{http.Error(w,"subscription temporarily unavailable",http.StatusServiceUnavailable);return}
	  if inbound==nil||client==nil||!subscriptionClientActive(inbound,client,time.Now()){http.NotFound(w,r);return}
	  liveInbound,liveClient=inbound,client
	 }
	 content:=sub.Content
	 if liveInbound!=nil&&liveClient!=nil{if live,ok:=renderLiveSubscription(liveInbound,liveClient,r.Host);ok{content=live}}
	 w.Header().Set("Content-Type","text/plain; charset=utf-8");w.Header().Set("Cache-Control","no-store, private, max-age=0");w.Header().Set("X-Content-Type-Options","nosniff")
	 _,_=w.Write([]byte(content))
	})
	mux.HandleFunc("GET /api/v1/auth/status",auth.status)
	mux.HandleFunc("POST /api/v1/auth/setup",auth.setup)
	mux.HandleFunc("POST /api/v1/auth/login",auth.login)
	mux.HandleFunc("POST /api/v1/auth/logout",auth.logout)
		mux.Handle("/api/v1/subscriptions",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
	 switch r.Method{
	 case http.MethodGet:
	  snapshot:=db.Snapshot();rows:=make([]map[string]any,0,len(snapshot.Subscriptions))
	  var engineRows []json.RawMessage;engineErr:=error(nil)
	  ec,configureErr:=engine.FromEnv();if configureErr!=nil{engineErr=configureErr}else{engineRows,engineErr=ec.ListInbounds()}
	  for _,sub:=range snapshot.Subscriptions{
	   row:=map[string]any{"token":sub.Token,"name":sub.Name,"inboundId":sub.InboundID,"createdAt":sub.CreatedAt,"status":"legacy"}
	   if sub.InboundID>0&&sub.Identity!=""{
	    if engineErr!=nil{row["status"]="unavailable"}else if inbound,client:=findSubscriptionClientInRows(engineRows,sub.InboundID,sub.Identity);inbound==nil||client==nil{row["status"]="missing"}else{
	     row["status"]=subscriptionStatus(inbound,client,time.Now())
	     up,down:=subscriptionUsage(inbound,client);row["usedBytes"]=up+down;row["upBytes"]=up;row["downBytes"]=down
	     row["expiryTime"]=numericValue(client["expiryTime"]);row["totalGB"]=numericValue(client["totalGB"])
	    }
	   }
	   rows=append(rows,row)
	  }
	  writeJSON(w,http.StatusOK,rows)
	 case http.MethodPost:
	  var in struct{Name string `json:"name"`;Content string `json:"content"`;InboundID int `json:"inboundId"`;Identity string `json:"identity"`}
	  if json.NewDecoder(http.MaxBytesReader(w,r.Body,64<<10)).Decode(&in)!=nil||strings.TrimSpace(in.Name)==""||len(in.Name)>100||len(strings.TrimSpace(in.Content))<8||len(in.Content)>48<<10||in.InboundID<=0||strings.TrimSpace(in.Identity)==""||strings.Contains(in.Identity,"/"){writeJSON(w,http.StatusBadRequest,response{"error":"subscription must reference a valid engine client"});return}
	  ec,err:=engine.FromEnv();if err!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"error":"VPN engine is not configured"});return}
	  inbound,client,err:=findSubscriptionClient(ec,in.InboundID,in.Identity);if err!=nil{writeJSON(w,http.StatusBadGateway,response{"error":"could not verify live VPN client"});return}
	  if inbound==nil||client==nil||!subscriptionClientActive(inbound,client,time.Now()){writeJSON(w,http.StatusConflict,response{"error":"VPN client does not exist, is disabled, or has expired"});return}
	  raw:=make([]byte,24);if _,err:=rand.Read(raw);err!=nil{writeJSON(w,http.StatusInternalServerError,response{"error":"could not create subscription token"});return}
	  sub:=store.Subscription{Token:hex.EncodeToString(raw),Name:strings.TrimSpace(in.Name),Content:strings.TrimSpace(in.Content),InboundID:in.InboundID,Identity:in.Identity,CreatedAt:time.Now().UTC()}
	  if err:=db.Update(func(s *store.State)error{s.Subscriptions=append(s.Subscriptions,sub);return nil});err!=nil{writeJSON(w,http.StatusInternalServerError,response{"error":"could not save subscription"});return}
	  writeJSON(w,http.StatusCreated,response{"token":sub.Token,"name":sub.Name,"inboundId":sub.InboundID,"createdAt":sub.CreatedAt})
	 default:writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"})
	 }
	})))
	mux.Handle("/api/v1/subscriptions/",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
	 token:=strings.TrimPrefix(r.URL.Path,"/api/v1/subscriptions/")
	 if token==""||strings.Contains(token,"/"){writeJSON(w,http.StatusBadRequest,response{"error":"invalid subscription token"});return}
	 if r.Method!=http.MethodDelete{writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"});return}
	 removed:=false
	 if err:=db.Update(func(s *store.State)error{next:=make([]store.Subscription,0,len(s.Subscriptions));for _,sub:=range s.Subscriptions{if sub.Token==token{removed=true;continue};next=append(next,sub)};s.Subscriptions=next;return nil});err!=nil{writeJSON(w,http.StatusInternalServerError,response{"error":"could not revoke subscription"});return}
	 if !removed{writeJSON(w,http.StatusNotFound,response{"error":"subscription not found"});return}
	 writeJSON(w,http.StatusOK,response{"revoked":true})
	})))
	mux.HandleFunc("GET /api/v1/health",func(w http.ResponseWriter,r *http.Request){writeJSON(w,http.StatusOK,response{"ok":true,"service":"amin-panel","version":Version,"time":time.Now().UTC().Format(time.RFC3339)})})
	mux.HandleFunc("GET /api/v1/capabilities",func(w http.ResponseWriter,r *http.Request){
		_,engineErr:=engine.FromEnv()
		writeJSON(w,http.StatusOK,response{"apiVersion":"v1","product":"AMIN PANEL","runtime":"native-go","engineBridge":true,"engineConfigured":engineErr==nil,"protocols":[]any{},"message":"AminUI API bridge is implemented; no protocol is advertised as production-ready until tunnel-level acceptance tests pass."})
	})
	mux.Handle("/api/v1/engine/openvpn-certificates",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.Method!=http.MethodPost{writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"});return}
		ec,err:=engine.FromEnv();if err!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"error":"real VPN engine is not configured"});return}
		out,err:=ec.GenerateOpenVPNCertificates();if err!=nil{writeJSON(w,http.StatusBadGateway,response{"error":err.Error()});return}
		w.Header().Set("Content-Type","application/json; charset=utf-8");_,_=w.Write(out)
	})))
	mux.Handle("/api/v1/engine/inbounds",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
	ec,err:=engine.FromEnv();if err!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"error":"real VPN engine is not configured"});return}
	switch r.Method{
	case http.MethodGet:
		rows,e:=ec.ListInbounds();if e!=nil{writeJSON(w,http.StatusBadGateway,response{"error":e.Error()});return}
		writeJSON(w,http.StatusOK,rows)
	case http.MethodPost:
		var in engine.InboundInput
		if json.NewDecoder(r.Body).Decode(&in)!=nil{writeJSON(w,http.StatusBadRequest,response{"error":"invalid inbound JSON"});return}
		out,e:=ec.AddInbound(in);if e!=nil{writeJSON(w,http.StatusBadGateway,response{"error":e.Error()});return}
		writeJSON(w,http.StatusCreated,out)
	default:writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"})
	}
	})))
	mux.Handle("/api/v1/engine/inbounds/",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		raw:=strings.TrimPrefix(r.URL.Path,"/api/v1/engine/inbounds/")
		id,e:=strconv.Atoi(raw);if e!=nil||id<=0{writeJSON(w,http.StatusBadRequest,response{"error":"invalid inbound id"});return}
		ec,e:=engine.FromEnv();if e!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"error":"real VPN engine is not configured"});return}
		switch r.Method{
		case http.MethodDelete:
			out,e:=ec.DeleteInbound(id);if e!=nil{writeJSON(w,http.StatusBadGateway,response{"error":e.Error()});return}
			writeJSON(w,http.StatusOK,out)
		case http.MethodPatch:
			var in engine.InboundInput
			if json.NewDecoder(r.Body).Decode(&in)!=nil{writeJSON(w,http.StatusBadRequest,response{"error":"invalid inbound JSON"});return}
			out,e:=ec.UpdateInbound(id,in);if e!=nil{writeJSON(w,http.StatusBadGateway,response{"error":e.Error()});return}
			w.Header().Set("Content-Type","application/json; charset=utf-8");_,_=w.Write(out)
		default:writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"})
		}
	})))
	mux.Handle("/api/v1/engine/clients",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		ec,err:=engine.FromEnv();if err!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"error":"real VPN engine is not configured"});return}
		switch r.Method {
		case http.MethodGet:
			inbounds,e:=ec.ListInbounds();if e!=nil{writeJSON(w,http.StatusBadGateway,response{"error":e.Error()});return}
			online,onlineErr:=ec.OnlineClients()
			lastOnline,_:=ec.LastOnline()
			writeJSON(w,http.StatusOK,flattenEngineClients(inbounds,online,lastOnline,onlineErr==nil))
		case http.MethodPost:
			var in struct{InboundID int `json:"inboundId"`;Settings json.RawMessage `json:"settings"`}
			if json.NewDecoder(r.Body).Decode(&in)!=nil{writeJSON(w,http.StatusBadRequest,response{"error":"invalid client JSON"});return}
			out,e:=ec.AddClient(in.InboundID,in.Settings);if e!=nil{writeJSON(w,http.StatusBadGateway,response{"error":e.Error()});return}
			w.Header().Set("Content-Type","application/json; charset=utf-8");w.WriteHeader(http.StatusCreated);_,_=w.Write(out)
		default:writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"})
		}
	})))
	mux.Handle("/api/v1/engine/clients/",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		parts:=strings.Split(strings.TrimPrefix(r.URL.Path,"/api/v1/engine/clients/"),"/")
		if len(parts)!=2||parts[1]==""{writeJSON(w,http.StatusBadRequest,response{"error":"expected inbound id and client identity"});return}
		id,e:=strconv.Atoi(parts[0]);if e!=nil||id<=0{writeJSON(w,http.StatusBadRequest,response{"error":"invalid inbound id"});return}
		ec,e:=engine.FromEnv();if e!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"error":"real VPN engine is not configured"});return}
		switch r.Method {
		case http.MethodDelete:
			out,e:=ec.DeleteClient(id,parts[1]);if e!=nil{writeJSON(w,http.StatusBadGateway,response{"error":e.Error()});return}
			w.Header().Set("Content-Type","application/json; charset=utf-8");_,_=w.Write(out)
		case http.MethodPatch:
			var in struct{Settings json.RawMessage `json:"settings"`}
			if json.NewDecoder(r.Body).Decode(&in)!=nil{writeJSON(w,http.StatusBadRequest,response{"error":"invalid client JSON"});return}
			out,e:=ec.UpdateClient(id,parts[1],in.Settings);if e!=nil{writeJSON(w,http.StatusBadGateway,response{"error":e.Error()});return}
			w.Header().Set("Content-Type","application/json; charset=utf-8");_,_=w.Write(out)
		default:writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"})
		}
	})))
	mux.Handle("/api/v1/overview",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){s:=db.Snapshot();writeJSON(w,http.StatusOK,response{"nodes":len(s.Nodes),"inbounds":len(s.Inbounds),"clients":len(s.Clients),"protocolAdaptersReady":0})})))
	mux.Handle("GET /api/v1/system/metrics",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){writeJSON(w,http.StatusOK,readHostMetrics())})))
	mux.Handle("GET /api/v1/nodes/locations",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
	 rows:=make([]map[string]any,0);for _,node:=range db.Snapshot().Nodes{ip:=net.ParseIP(node.Address);if ip==nil{continue};geo:=lookupNodeGeo(ip.String());if geo.Latitude==0&&geo.Longitude==0{continue};rows=append(rows,map[string]any{"id":node.ID,"name":node.Name,"address":node.Address,"status":node.Status,"city":geo.City,"country":geo.Country,"countryCode":geo.CountryCode,"latitude":geo.Latitude,"longitude":geo.Longitude})}
	 writeJSON(w,http.StatusOK,rows)
	})))
	mux.Handle("/api/v1/nodes",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.Method==http.MethodGet{writeJSON(w,http.StatusOK,publicNodes(db.Snapshot().Nodes));return}
		if r.Method!=http.MethodPost{writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"});return}
		var in struct{Name string `json:"name"`;Address string `json:"address"`;AgentAddress string `json:"agentAddress"`;AgentPort int `json:"agentPort"`;AgentTLS bool `json:"agentTLS"`;AgentToken string `json:"agentToken"`}
		if json.NewDecoder(r.Body).Decode(&in)!=nil||len(strings.TrimSpace(in.Name))<2||len(in.Name)>80||net.ParseIP(in.Address)==nil||in.AgentPort<1||in.AgentPort>65535||len(strings.TrimSpace(in.AgentToken))<32{writeJSON(w,http.StatusBadRequest,response{"error":"invalid node fields; include IP addresses, a valid agent port and an agent token of at least 32 characters"});return}
		agentAddress:=strings.TrimSpace(in.AgentAddress);if agentAddress==""{agentAddress=in.Address}
		agentIP:=net.ParseIP(agentAddress)
		if agentIP==nil{writeJSON(w,http.StatusBadRequest,response{"error":"agentAddress must be an IP address"});return}
		if !agentAddressAllowed(agentIP,in.AgentTLS){writeJSON(w,http.StatusBadRequest,response{"error":"plain HTTP agents are allowed only on private or loopback IPs; use HTTPS for public agents"});return}
		id:=newID();encryptedToken,e:=vault.Encrypt(strings.TrimSpace(in.AgentToken));if e!=nil{writeJSON(w,http.StatusInternalServerError,response{"error":"could not encrypt node token"});return};n:=store.Node{ID:id,Name:strings.TrimSpace(in.Name),Address:in.Address,AgentAddress:agentAddress,AgentPort:in.AgentPort,AgentTLS:in.AgentTLS,AgentTokenEncrypted:encryptedToken,Status:"unpaired",CreatedAt:time.Now().UTC()}
		if e:=db.Update(func(s *store.State)error{s.Nodes=append(s.Nodes,n);return nil});e!=nil{writeJSON(w,http.StatusInternalServerError,response{"error":"storage failure"});return}
		writeJSON(w,http.StatusCreated,publicNode(n))
	})))
	mux.Handle("/api/v1/nodes/",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		raw:=strings.TrimPrefix(r.URL.Path,"/api/v1/nodes/")
		if r.Method==http.MethodDelete && raw!="" && !strings.Contains(raw,"/") {
			found,inUse:=false,false
			err:=db.Update(func(s *store.State)error{
				for _,inbound:=range s.Inbounds{if inbound.NodeID==raw{inUse=true;return nil}}
				for i,node:=range s.Nodes{if node.ID==raw{s.Nodes=append(s.Nodes[:i],s.Nodes[i+1:]...);found=true;break}}
				return nil
			})
			if err!=nil{writeJSON(w,http.StatusInternalServerError,response{"error":"storage failure"});return}
			if inUse{writeJSON(w,http.StatusConflict,response{"error":"remove or migrate the node's assigned inbounds before deleting it"});return}
			if !found{writeJSON(w,http.StatusNotFound,response{"error":"node not found"});return}
			writeJSON(w,http.StatusOK,response{"ok":true,"deleted":raw});return
		}
		if r.Method!=http.MethodGet{writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"});return}
		if !strings.HasSuffix(raw,"/health"){writeJSON(w,http.StatusNotFound,response{"error":"node route not found"});return}
		id:=strings.TrimSuffix(raw,"/health")
		var node store.Node;found:=false
		for _,candidate:=range db.Snapshot().Nodes{if candidate.ID==id{node=candidate;found=true;break}}
		if !found{writeJSON(w,http.StatusNotFound,response{"error":"node not found"});return}
		host:=node.AgentAddress;if host==""{host=node.Address}
		ip:=net.ParseIP(host);if ip==nil{writeJSON(w,http.StatusBadRequest,response{"error":"invalid stored agent address"});return}
		if !agentAddressAllowed(ip,node.AgentTLS){writeJSON(w,http.StatusBadRequest,response{"error":"refusing plain HTTP to a public agent address"});return}
		scheme:="http";if node.AgentTLS{scheme="https"}
		target:=scheme+"://"+net.JoinHostPort(host,strconv.Itoa(node.AgentPort))+"/health"
		req,e:=http.NewRequestWithContext(r.Context(),http.MethodGet,target,nil);if e!=nil{writeJSON(w,http.StatusBadRequest,response{"error":"invalid agent request"});return}
		hc:=http.Client{Timeout:4*time.Second,CheckRedirect:func(_ *http.Request,_ []*http.Request)error{return http.ErrUseLastResponse}}
		resp,e:=hc.Do(req)
		if e!=nil{_ = db.Update(func(s *store.State)error{for i:=range s.Nodes{if s.Nodes[i].ID==id{s.Nodes[i].Status="offline";s.Nodes[i].LastError=e.Error()}};return nil});writeJSON(w,http.StatusBadGateway,response{"error":"agent health check failed: "+e.Error()});return}
		defer resp.Body.Close()
		var health map[string]any
		if resp.StatusCode!=http.StatusOK||json.NewDecoder(http.MaxBytesReader(w,resp.Body,1<<20)).Decode(&health)!=nil{
			msg:="agent returned an invalid health response";if resp.StatusCode!=http.StatusOK{msg="agent health HTTP "+strconv.Itoa(resp.StatusCode)}
			_ = db.Update(func(s *store.State)error{for i:=range s.Nodes{if s.Nodes[i].ID==id{s.Nodes[i].Status="offline";s.Nodes[i].LastError=msg}};return nil})
			writeJSON(w,http.StatusBadGateway,response{"error":msg});return
		}
		healthOK := false
		version, _ := health["version"].(string)
		if ok, exists := health["ok"].(bool); exists && ok { healthOK = true }
		if health["status"] == "ok" { healthOK = true }
		if success, exists := health["success"].(bool); exists && success {
			if obj, ok := health["obj"].(map[string]any); ok {
				if service, _ := obj["service"].(string); service == "amin-node-agent" { healthOK = true }
				if v, ok := obj["version"].(string); ok { version = v }
			}
		}
		if !healthOK {
			msg:="agent health response did not identify a healthy agent"
			_ = db.Update(func(s *store.State)error{for i:=range s.Nodes{if s.Nodes[i].ID==id{s.Nodes[i].Status="offline";s.Nodes[i].LastError=msg}};return nil})
			writeJSON(w,http.StatusBadGateway,response{"error":msg,"health":health});return
		}
		now:=time.Now().UTC()
		if e=db.Update(func(s *store.State)error{for i:=range s.Nodes{if s.Nodes[i].ID==id{s.Nodes[i].Status="online";s.Nodes[i].AgentVersion=version;s.Nodes[i].LastSeen=&now;s.Nodes[i].LastError=""}};return nil});e!=nil{writeJSON(w,http.StatusInternalServerError,response{"error":"failed to persist node health"});return}
		node.Status="online";node.AgentVersion=version;node.LastSeen=&now;node.LastError=""
		writeJSON(w,http.StatusOK,response{"node":publicNode(node),"health":health,"checkedAt":now})
	})))
	mux.Handle("/api/v1/node-agent/",auth.require(http.HandlerFunc(nodeAgentHandler(db,vault))))
	mux.Handle("/api/v1/inbounds",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.Method==http.MethodGet{writeJSON(w,http.StatusOK,db.Snapshot().Inbounds);return}
		if r.Method!=http.MethodPost{writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"});return}
		var in struct{NodeID string `json:"nodeId"`;Name string `json:"name"`;Protocol string `json:"protocol"`;Port int `json:"port"`}
		if json.NewDecoder(r.Body).Decode(&in)!=nil||len(in.Name)<2||len(in.Name)>80||in.Port<1||in.Port>65535||!validProtocol(in.Protocol){writeJSON(w,http.StatusBadRequest,response{"error":"invalid inbound fields"});return}
		snap:=db.Snapshot();found:=false;for _,n:=range snap.Nodes{if n.ID==in.NodeID{found=true}}
		if !found{writeJSON(w,http.StatusBadRequest,response{"error":"node not found"});return}
		id:=newID();v:=store.Inbound{ID:id,NodeID:in.NodeID,Name:in.Name,Protocol:in.Protocol,Port:in.Port,Status:"planned-no-adapter",CreatedAt:time.Now().UTC()}
		if e:=db.Update(func(s *store.State)error{s.Inbounds=append(s.Inbounds,v);return nil});e!=nil{writeJSON(w,http.StatusInternalServerError,response{"error":"storage failure"});return}
		writeJSON(w,http.StatusCreated,v)
	})))
	mux.Handle("/api/v1/clients",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.Method==http.MethodGet{writeJSON(w,http.StatusOK,db.Snapshot().Clients);return}
		writeJSON(w,http.StatusNotImplemented,response{"error":"client provisioning is unavailable until protocol adapters are installed"})
	})))
	mux.Handle("/",http.FileServer(http.Dir("web")))
	return securityHeaders(mux)
}
func agentAddressAllowed(ip net.IP, useTLS bool) bool {
	if ip == nil { return false }
	return useTLS || ip.IsPrivate() || ip.IsLoopback()
}
func flattenEngineClients(inbounds []json.RawMessage, onlineEmails []string, lastOnlineByEmail map[string]int64, onlineKnown bool) []map[string]any {
	rows:=make([]map[string]any,0)
	onlineSet:=make(map[string]bool,len(onlineEmails))
	for _,email:=range onlineEmails { onlineSet[strings.ToLower(email)]=true }
	for _,raw:=range inbounds {
		var inbound map[string]any
		if json.Unmarshal(raw,&inbound)!=nil { continue }
		settings:=map[string]any{}
		switch v:=inbound["settings"].(type) {
		case string: _=json.Unmarshal([]byte(v),&settings)
		case map[string]any: settings=v
		}
		statsByEmail:=map[string]map[string]any{}
		if stats,ok:=inbound["clientStats"].([]any);ok {
			for _,entry:=range stats {
				if stat,ok:=entry.(map[string]any);ok {
					if email,ok:=stat["email"].(string);ok { statsByEmail[strings.ToLower(email)]=stat }
				}
			}
		}
		clients,_:=settings["clients"].([]any)
		protocol,_:=inbound["protocol"].(string)
		id,_:=inbound["id"].(float64)
		for _,entry:=range clients {
			client,ok:=entry.(map[string]any);if !ok{continue}
			identity:=clientIdentity(protocol,client)
			if identity=="" { continue }
			email,_:=client["email"].(string)
			stat:=statsByEmail[strings.ToLower(email)]
			up,down:=client["up"],client["down"]
			if stat!=nil { if v,ok:=stat["up"];ok{up=v};if v,ok:=stat["down"];ok{down=v} }
			var onlineValue any
			if onlineKnown { onlineValue=onlineSet[strings.ToLower(email)] }
			rows=append(rows,map[string]any{
				"inboundId":int(id),"inboundName":inbound["remark"],"inboundPort":inbound["port"],
				"protocol":protocol,"identity":identity,"email":email,"username":client["id"],
				"enable":client["enable"],"expiryTime":client["expiryTime"],"totalGB":client["totalGB"],
				"limitIp":client["limitIp"],"up":up,"down":down,
				"online":onlineValue,
				"lastOnline":lastOnlineByEmail[strings.ToLower(email)],"raw":client,
			})
		}
	}
	return rows
}

func clientIdentity(protocol string, client map[string]any) string {
	switch protocol {
	case "l2tp","pptp","openvpn","openconnect","sstp","ikev2","trojan","anytls","naive":
		if v,ok:=client["password"].(string);ok{return v}
	case "shadowsocks":
		if v,ok:=client["email"].(string);ok{return v}
	case "hysteria","hysteria2":
		if v,ok:=client["auth"].(string);ok{return v}
	default:
		if v,ok:=client["id"].(string);ok{return v}
	}
	return ""
}

func validProtocol(p string)bool{switch p{case "pptp","l2tp","l2tp-raw","l2tp-ipsec","openvpn","openconnect","sstp","ikev2","wireguard","wg-c","amneziawg","awg","gre","mtproto","ssh","vless","vmess","trojan","shadowsocks","anytls","tuic","naive","hysteria","hysteria2":return true};return false}
func newID()string{b:=make([]byte,16);if _,e:=rand.Read(b);e!=nil{return strconv.FormatInt(time.Now().UnixNano(),36)};return hex.EncodeToString(b)}
func writeJSON(w http.ResponseWriter,status int,v any){w.Header().Set("Content-Type","application/json; charset=utf-8");w.WriteHeader(status);_ = json.NewEncoder(w).Encode(v)}
func securityHeaders(next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.Header().Set("X-Content-Type-Options","nosniff");w.Header().Set("Referrer-Policy","no-referrer");w.Header().Set("X-Frame-Options","DENY");w.Header().Set("Content-Security-Policy","default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data: https://images.unsplash.com https://upload.wikimedia.org; connect-src 'self'; frame-ancestors 'none'");next.ServeHTTP(w,r)})}

func findSubscriptionClient(ec *engine.Client,inboundID int,identity string)(map[string]any,map[string]any,error){
	rows,err:=ec.ListInbounds();if err!=nil{return nil,nil,err}
	inbound,client:=findSubscriptionClientInRows(rows,inboundID,identity);return inbound,client,nil
}
func findSubscriptionClientInRows(rows []json.RawMessage,inboundID int,identity string)(map[string]any,map[string]any){
	for _,raw:=range rows{
		var inbound map[string]any
		if json.Unmarshal(raw,&inbound)!=nil{continue}
		id,_:=inbound["id"].(float64);if int(id)!=inboundID{continue}
		settings:=objectValue(inbound["settings"]);clients,_:=settings["clients"].([]any)
		for _,entry:=range clients{client,ok:=entry.(map[string]any);if !ok{continue};if clientIdentity(stringValue(inbound["protocol"]),client)==identity{return inbound,client}}
		return inbound,nil
	}
	return nil,nil
}
func subscriptionStatus(inbound,client map[string]any,now time.Time)string{
	if enabled,ok:=inbound["enable"].(bool);ok&&!enabled{return "disabled"}
	if enabled,ok:=client["enable"].(bool);ok&&!enabled{return "disabled"}
	expiry:=numericValue(client["expiryTime"]);if expiry>0&&expiry<=float64(now.UnixMilli()){return "expired"}
	return "active"
}
func subscriptionUsage(inbound,client map[string]any)(float64,float64){
	up,down:=numericValue(client["up"]),numericValue(client["down"])
	stats,_:=inbound["clientStats"].([]any);email:=strings.ToLower(stringValue(client["email"]))
	for _,entry:=range stats{stat,ok:=entry.(map[string]any);if !ok{continue};if strings.ToLower(stringValue(stat["email"]))==email&&email!=""{if _,ok:=stat["up"];ok{up=numericValue(stat["up"])};if _,ok:=stat["down"];ok{down=numericValue(stat["down"])};break}}
	return up,down
}
func stringValue(v any)string{s,_:=v.(string);return s}
func numericValue(v any)float64{switch n:=v.(type){case float64:return n;case int:return float64(n);case int64:return float64(n);case json.Number:f,_:=n.Float64();return f;case string:f,_:=strconv.ParseFloat(strings.TrimSpace(n),64);return f};return 0}
func subscriptionClientActive(inbound,client map[string]any,now time.Time)bool{
	if enabled,ok:=inbound["enable"].(bool);ok&&!enabled{return false}
	if enabled,ok:=client["enable"].(bool);ok&&!enabled{return false}
	// 3x-ui-compatible expiryTime is a Unix timestamp in milliseconds; zero means unlimited.
	expiry:=numericValue(client["expiryTime"])
	if expiry>0&&expiry<=float64(now.UnixMilli()){return false}
	return true
}

func renderLiveSubscription(inbound,client map[string]any,requestHost string)(string,bool){
	host:=strings.TrimSpace(requestHost)
	if h,_,err:=net.SplitHostPort(host);err==nil{host=h}else{host=strings.Trim(host,"[]")}
	if host==""||host=="0.0.0.0"||host=="::"||host=="localhost"||host=="127.0.0.1"||host=="::1"{return "",false}
	port:=int(numericValue(inbound["port"]));if port<1||port>65535{return "",false}
	protocol:=strings.ToLower(stringValue(inbound["protocol"]))
	identity:=clientIdentity(protocol,client);if identity==""{return "",false}
	name:=stringValue(client["email"]);if name==""{name=stringValue(client["id"])};if name==""{name="AMIN VPN"}
	stream:=objectValue(inbound["streamSettings"])
	network:=stringValue(stream["network"]);if network==""{network="tcp"}
	security:=stringValue(stream["security"])
	query:=url.Values{"type":[]string{network}}
	sni,fp:="", "chrome"
	if security=="tls"{tls:=objectValue(stream["tlsSettings"]);sni=stringValue(tls["serverName"]);if stringValue(tls["fingerprint"])!=""{fp=stringValue(tls["fingerprint"])};if alpn:=stringValue(tls["alpn"]);alpn!=""{query.Set("alpn",alpn)}}
	if security=="reality"{reality:=objectValue(stream["realitySettings"]);sni=stringValue(reality["serverName"]);if stringValue(reality["fingerprint"])!=""{fp=stringValue(reality["fingerprint"])};if key:=stringValue(reality["publicKey"]);key!=""{query.Set("pbk",key)};if sid:=stringValue(reality["shortId"]);sid!=""{query.Set("sid",sid)};if spx:=stringValue(reality["spiderX"]);spx!=""{query.Set("spx",spx)}}
	if security!=""&&security!="none"{if sni!=""{query.Set("sni",sni)};query.Set("fp",fp);query.Set("security",security)}
	if network=="ws"{ws:=objectValue(stream["wsSettings"]);if path:=stringValue(ws["path"]);path!=""{query.Set("path",path)}else{query.Set("path","/")};headers:=objectValue(ws["headers"]);if h:=stringValue(headers["Host"]);h!=""{query.Set("host",h)}}
	if network=="grpc"{grpc:=objectValue(stream["grpcSettings"]);if service:=stringValue(grpc["serviceName"]);service!=""{query.Set("serviceName",service)}}
	addr:=net.JoinHostPort(host,strconv.Itoa(port));tag:=url.QueryEscape(name)
	switch protocol{
	case "vless","trojan":
		scheme:=protocol;return scheme+"://"+url.QueryEscape(identity)+"@"+addr+"?"+query.Encode()+"#"+tag,true
	case "vmess":
		cfg:=map[string]any{"v":"2","ps":name,"add":host,"port":strconv.Itoa(port),"id":identity,"aid":"0","scy":"auto","net":network,"type":"none","host":"","path":"","tls":""}
		if network=="ws"{ws:=objectValue(stream["wsSettings"]);headers:=objectValue(ws["headers"]);cfg["host"]=stringValue(headers["Host"]);cfg["path"]=stringValue(ws["path"])}
		if security=="tls"{cfg["tls"]="tls";if sni!=""{cfg["sni"]=sni}}
		b,err:=json.Marshal(cfg);if err!=nil{return "",false};return "vmess://"+base64.StdEncoding.EncodeToString(b),true
	case "shadowsocks":
		settings:=objectValue(inbound["settings"]);method:=stringValue(client["method"]);if method==""{method=stringValue(settings["method"])};password:=stringValue(client["password"]);if method==""||password==""{return "",false}
		user:=base64.StdEncoding.EncodeToString([]byte(method+":"+password));return "ss://"+user+"@"+addr+"?"+query.Encode()+"#"+tag,true
	case "anytls":
		password:=stringValue(client["password"]);if password==""{password=identity};if password==""{return "",false};if sni==""{sni=host};q:=url.Values{"security":[]string{"tls"},"sni":[]string{sni}};return "anytls://"+url.QueryEscape(password)+"@"+addr+"?"+q.Encode()+"#"+tag,true
	case "hysteria","hysteria2":
		password:=stringValue(client["password"]);if password==""{password=stringValue(client["auth"])};if password==""{password=identity};if password==""{return "",false};q:=url.Values{"insecure":[]string{"0"}};if sni!=""{q.Set("sni",sni)};settings:=objectValue(inbound["settings"]);if obfs:=stringValue(settings["obfs"]);obfs!=""{q.Set("obfs",obfs)};if obfsPass:=stringValue(settings["obfsPassword"]);obfsPass!=""{q.Set("obfs-password",obfsPass)};return "hysteria2://"+url.QueryEscape(password)+"@"+addr+"/?"+q.Encode()+"#"+tag,true
	default:return "",false
	}
}
func objectValue(value any)map[string]any{
	switch v:=value.(type){case map[string]any:return v;case string:out:=map[string]any{};_ = json.Unmarshal([]byte(v),&out);return out;case json.RawMessage:out:=map[string]any{};_ = json.Unmarshal(v,&out);return out}
	return map[string]any{}
}
