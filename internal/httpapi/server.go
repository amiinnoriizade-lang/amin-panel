package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/amiinnoriizade-lang/amin-panel/internal/store"
)

type response map[string]any

var Version = "0.2.0"

func New() http.Handler {
	dataPath:=os.Getenv("AMIN_PANEL_DATA")
	if dataPath==""{dataPath="/var/lib/amin-panel/state.json"}
	db,err:=store.Open(dataPath);if err!=nil{panic(err)}
	auth:=newAuth(db)
	mux:=http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health",func(w http.ResponseWriter,r *http.Request){writeJSON(w,http.StatusOK,response{"ok":true,"service":"amin-panel","version":Version,"time":time.Now().UTC().Format(time.RFC3339)})})
	mux.HandleFunc("GET /api/v1/capabilities",func(w http.ResponseWriter,r *http.Request){writeJSON(w,http.StatusOK,response{"apiVersion":"v1","product":"AMIN PANEL","runtime":"native-go","protocols":[]any{},"message":"No protocol adapter is enabled in this build."})})
	mux.HandleFunc("GET /api/v1/auth/status",auth.status)
	mux.Handle("/api/v1/server/location",auth.require(http.HandlerFunc(serverLocationHandler)))
	mux.HandleFunc("POST /api/v1/auth/setup",auth.setup)
	mux.HandleFunc("POST /api/v1/auth/login",auth.login)
	mux.HandleFunc("POST /api/v1/auth/logout",auth.logout)
	mux.Handle("/api/v1/overview",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){s:=db.Snapshot();writeJSON(w,http.StatusOK,response{"nodes":len(s.Nodes),"inbounds":len(s.Inbounds),"clients":len(s.Clients),"protocolAdaptersReady":0})})))
	mux.Handle("/api/v1/nodes",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.Method==http.MethodGet{writeJSON(w,http.StatusOK,db.Snapshot().Nodes);return}
		if r.Method!=http.MethodPost{writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"});return}
		var in struct{Name string `json:"name"`;Address string `json:"address"`;AgentPort int `json:"agentPort"`;Country string `json:"country"`;CountryCode string `json:"countryCode"`;City string `json:"city"`}
		if json.NewDecoder(r.Body).Decode(&in)!=nil||len(strings.TrimSpace(in.Name))<2||len(in.Name)>80||net.ParseIP(in.Address)==nil||in.AgentPort<1||in.AgentPort>65535{writeJSON(w,http.StatusBadRequest,response{"error":"invalid node fields; use an IP address and valid agent port"});return}
		id:=newID();n:=store.Node{ID:id,Name:in.Name,Address:in.Address,AgentPort:in.AgentPort,Country:strings.TrimSpace(in.Country),CountryCode:strings.ToUpper(strings.TrimSpace(in.CountryCode)),City:strings.TrimSpace(in.City),Status:"unpaired",CreatedAt:time.Now().UTC()}
		if e:=db.Update(func(s *store.State)error{s.Nodes=append(s.Nodes,n);return nil});e!=nil{writeJSON(w,http.StatusInternalServerError,response{"error":"storage failure"});return}
		writeJSON(w,http.StatusCreated,n)
	})))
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
func validProtocol(p string)bool{switch p{case "pptp","l2tp","l2tp-ipsec","openvpn","openconnect","sstp","ikev2","wireguard","amneziawg","gre","mtproto","ssh":return true};return false}
func newID()string{b:=make([]byte,16);if _,e:=rand.Read(b);e!=nil{return strconv.FormatInt(time.Now().UnixNano(),36)};return hex.EncodeToString(b)}
func writeJSON(w http.ResponseWriter,status int,v any){w.Header().Set("Content-Type","application/json; charset=utf-8");w.WriteHeader(status);_ = json.NewEncoder(w).Encode(v)}
func securityHeaders(next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.Header().Set("X-Content-Type-Options","nosniff");w.Header().Set("Referrer-Policy","no-referrer");w.Header().Set("X-Frame-Options","DENY");w.Header().Set("Content-Security-Policy","default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data: https://upload.wikimedia.org; connect-src 'self'; frame-ancestors 'none'");next.ServeHTTP(w,r)})}
