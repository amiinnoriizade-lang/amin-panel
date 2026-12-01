package httpapi

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"math"
	"net/url"
	"reflect"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/amiinnoriizade-lang/amin-panel/internal/store"
	"github.com/amiinnoriizade-lang/amin-panel/internal/agent"
	"github.com/amiinnoriizade-lang/amin-panel/internal/engine"
	resellerledger "github.com/amiinnoriizade-lang/amin-panel/internal/reseller"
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
	// Public per-client subscription endpoints. Tokens are high-entropy capabilities.
	mux.HandleFunc("GET /sub/{token}", func(w http.ResponseWriter, r *http.Request) {
		token := r.PathValue("token")
		if len(token) != 48 { http.NotFound(w, r); return }
		var sub *store.Subscription
		for _, candidate := range db.Snapshot().Subscriptions { if candidate.Token == token { copy := candidate; sub = &copy; break } }
		if sub == nil || sub.Content == "" { http.NotFound(w, r); return }
		content, contentType, filename := sub.Content, "text/plain; charset=utf-8", ""
		if sub.InboundID > 0 && sub.Identity != "" {
			ec, err := engine.FromEnv()
			if err != nil { http.Error(w, "subscription temporarily unavailable", http.StatusServiceUnavailable); return }
			inbound, client, err := findSubscriptionClient(ec, sub.InboundID, sub.Identity)
			if err != nil { http.Error(w, "subscription temporarily unavailable", http.StatusServiceUnavailable); return }
			if inbound == nil || client == nil || !subscriptionClientActive(inbound, client, time.Now()) { http.NotFound(w, r); return }
			host := subscriptionRequestHost(r)
			if live, ok := renderLiveSubscription(inbound, client, host); ok {
				content = live
			} else if native, nativeErr := renderNativeSubscription(ec, inbound, client, sub.InboundID, sub.Identity, host); nativeErr == nil {
				content, filename = native.Content, native.Filename
				if strings.HasSuffix(strings.ToLower(filename), ".ovpn") { contentType = "application/x-openvpn-profile" }
			} else if isNativeSubscriptionProtocol(stringValue(inbound["protocol"])) {
				http.Error(w, "subscription configuration is temporarily unavailable", http.StatusServiceUnavailable); return
			} else if decoded, decodeErr := base64.StdEncoding.DecodeString(content); decodeErr == nil { content = string(decoded) }
		} else if decoded, decodeErr := base64.StdEncoding.DecodeString(content); decodeErr == nil { content = string(decoded) }
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-store, private, max-age=0")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if filename != "" { w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename)) }
		_, _ = w.Write([]byte(content))
	})
	mux.HandleFunc("GET /subscription/{token}", func(w http.ResponseWriter, r *http.Request) {
		token := r.PathValue("token")
		if len(token) != 48 { http.NotFound(w, r); return }
		var sub *store.Subscription
		for _, candidate := range db.Snapshot().Subscriptions { if candidate.Token == token { copy := candidate; sub = &copy; break } }
		if sub == nil || sub.Content == "" { http.NotFound(w, r); return }
		config := sub.Content
		status, protocol := "فعال", ""
		usedText, quotaText, expiryText := "—", "نامحدود", "بدون انقضا"
		usagePercent, hasUsage := 0, false
		details, filename, qrText := "", "", ""
		if sub.InboundID > 0 && sub.Identity != "" {
			ec, err := engine.FromEnv()
			if err != nil { http.Error(w, "اشتراک موقتاً در دسترس نیست", http.StatusServiceUnavailable); return }
			inbound, client, err := findSubscriptionClient(ec, sub.InboundID, sub.Identity)
			if err != nil { http.Error(w, "اشتراک موقتاً در دسترس نیست", http.StatusServiceUnavailable); return }
			if inbound == nil || client == nil || !subscriptionClientActive(inbound, client, time.Now()) { http.NotFound(w, r); return }
			protocol = stringValue(inbound["protocol"])
			up, down := subscriptionUsage(inbound, client)
			used := up + down
			quota := numericValue(client["totalGB"])
			usedText = humanBytes(used)
			if quota > 0 { quotaText = humanBytes(quota); hasUsage = true; usagePercent = int(math.Min(100, math.Max(0, used/quota*100))) }
			if expiry := int64(numericValue(client["expiryTime"])); expiry > 0 { expiryText = time.UnixMilli(expiry).Format("2006-01-02 15:04") }
			host := subscriptionRequestHost(r)
			if live, ok := renderLiveSubscription(inbound, client, host); ok {
				config = live
			} else if native, nativeErr := renderNativeSubscription(ec, inbound, client, sub.InboundID, sub.Identity, host); nativeErr == nil {
				config, details, filename, qrText = native.Content, native.Details, native.Filename, native.QRText
			} else if isNativeSubscriptionProtocol(protocol) {
				http.Error(w, "صفحه اشتراک موقتاً قابل تولید نیست", http.StatusServiceUnavailable); return
			} else if decoded, decodeErr := base64.StdEncoding.DecodeString(config); decodeErr == nil { config = string(decoded) }
		} else if decoded, decodeErr := base64.StdEncoding.DecodeString(config); decodeErr == nil { config = string(decoded) }
		baseURL := shopPublicURL()
		if baseURL == "" { scheme := "https"; if r.TLS == nil && !strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") { scheme = "http" }; baseURL = scheme + "://" + r.Host }
		subscriptionURL := strings.TrimRight(baseURL, "/") + "/sub/" + token
		pageURL := strings.TrimRight(baseURL, "/") + "/subscription/" + token
		if qrText == "" { if filename == "amin-client.ovpn" || !isNativeSubscriptionProtocol(protocol) { qrText = subscriptionURL } else { qrText = pageURL } }
		data := struct { Name, Status, Protocol, Usage, Quota, Expiry, URL, PageURL, Config, QRText, Details, Filename string; UsagePercent int; HasUsage bool }{sub.Name, status, strings.ToUpper(protocol), usedText, quotaText, expiryText, subscriptionURL, pageURL, config, qrText, details, filename, usagePercent, hasUsage}
		page := template.Must(template.New("subscription").Parse(subscriptionPageHTML))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store, private, max-age=0")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'self' 'unsafe-inline'; img-src data:; base-uri 'none'; frame-ancestors 'none'")
		if err := page.Execute(w, data); err != nil { return }
	})
	mux.HandleFunc("GET /api/v1/auth/status",auth.status)
	mux.HandleFunc("POST /api/v1/auth/setup",auth.setup)
	mux.HandleFunc("POST /api/v1/auth/login",auth.login)
	mux.HandleFunc("POST /api/v1/auth/logout",auth.logout)
		mux.Handle("/api/v1/reseller/me",auth.requireReseller(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
	 if r.Method!=http.MethodGet{writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"});return}
	 sess,ok:=auth.sessionForRequest(r);if !ok{writeJSON(w,http.StatusUnauthorized,response{"error":"session expired"});return}
	 for _,v:=range db.Snapshot().Resellers{if v.ID==sess.resellerID{writeJSON(w,http.StatusOK,resellerPublicView(v));return}}
	 writeJSON(w,http.StatusUnauthorized,response{"error":"reseller account no longer exists"})
	})))
	mux.Handle("/api/v1/reseller/inbounds",auth.requireReseller(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
	 if r.Method!=http.MethodGet{writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"});return}
	 sess,ok:=auth.sessionForRequest(r);if !ok{writeJSON(w,http.StatusUnauthorized,response{"error":"session expired"});return}
	 var resellerProfile *store.Reseller;for _,v:=range db.Snapshot().Resellers{if v.ID==sess.resellerID{copy:=v;resellerProfile=&copy;break}}
	 if resellerProfile==nil||!resellerProfile.Enable{writeJSON(w,http.StatusForbidden,response{"error":"reseller account is disabled"});return}
	 ec,err:=engine.FromEnv();if err!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"error":"VPN engine is not configured"});return};rows,err:=ec.ListInbounds();if err!=nil{writeJSON(w,http.StatusBadGateway,response{"error":"could not list VPN inbounds"});return}
	 allowed:=map[int]bool{};for _,id:=range resellerProfile.InboundIDs{allowed[id]=true};out:=make([]map[string]any,0)
	 for _,raw:=range rows{var v map[string]any;if json.Unmarshal(raw,&v)!=nil{continue};id:=int(numericValue(v["id"]));if !allowed[id]{continue};settings:=objectValue(v["settings"]);for _,secret:=range []string{"clients","ipsecPsk","caKey","serverKey","privateKey","password","tlsCrypt"}{delete(settings,secret)};v["settings"]=settings;stream:=objectValue(v["streamSettings"]);reality:=objectValue(stream["realitySettings"]);delete(reality,"privateKey");if len(reality)>0{stream["realitySettings"]=reality};v["streamSettings"]=stream;delete(v,"clientStats");out=append(out,v)}
	 writeJSON(w,http.StatusOK,out)
	})))
	mux.Handle("/api/v1/reseller/clients",auth.requireReseller(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
	 sess,ok:=auth.sessionForRequest(r);if !ok{writeJSON(w,http.StatusUnauthorized,response{"error":"session expired"});return}
	 if r.Method==http.MethodPost{handleResellerCreateClient(w,r,db,sess);return}
	 if r.Method!=http.MethodGet{writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"});return}
	 snapshot:=db.Snapshot();var profile *store.Reseller;for _,v:=range snapshot.Resellers{if v.ID==sess.resellerID{copy:=v;profile=&copy;break}}
	 if profile==nil||!profile.Enable{writeJSON(w,http.StatusForbidden,response{"error":"reseller account is disabled"});return}
	 ec,err:=engine.FromEnv();if err!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"error":"VPN engine is not configured"});return};inbounds,err:=ec.ListInbounds();if err!=nil{writeJSON(w,http.StatusBadGateway,response{"error":"could not list VPN clients"});return}
	 allowed:=map[int]bool{};for _,id:=range profile.InboundIDs{allowed[id]=true}
	 all:=flattenEngineClients(inbounds,nil,nil,false);owned:=map[string]store.ResellerClient{};for _,v:=range snapshot.ResellerClients{if v.ResellerID==sess.resellerID{owned[strconv.Itoa(v.InboundID)+":"+v.Identity]=v}}
	 out:=make([]map[string]any,0);updates:=map[string]int64{}
	 for _,row:=range all{id:=int(numericValue(row["inboundId"]));if !allowed[id]{continue};identity:=stringValue(row["identity"]);key:=strconv.Itoa(id)+":"+identity;owner,ok:=owned[key];if !ok{continue};used:=numericValue(row["up"])+numericValue(row["down"]);if int64(used)>owner.ConsumedBytes{owner.ConsumedBytes=int64(used);updates[key]=owner.ConsumedBytes};row["chargedBytes"]=owner.ChargedBytes;row["consumedBytes"]=owner.ConsumedBytes;out=append(out,row)}
	 if len(updates)>0{_ = db.Update(func(st *store.State)error{for i:=range st.ResellerClients{if st.ResellerClients[i].ResellerID!=sess.resellerID{continue};key:=strconv.Itoa(st.ResellerClients[i].InboundID)+":"+st.ResellerClients[i].Identity;if value,ok:=updates[key];ok&&value>st.ResellerClients[i].ConsumedBytes{st.ResellerClients[i].ConsumedBytes=value}};return nil})}
	 writeJSON(w,http.StatusOK,out)
	})))
	mux.Handle("/api/v1/reseller/subscriptions",auth.requireReseller(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
	 sess,ok:=auth.sessionForRequest(r);if !ok{writeJSON(w,http.StatusUnauthorized,response{"error":"session expired"});return}
	 switch r.Method{
	 case http.MethodGet:
	  snapshot:=db.Snapshot();var engineRows []json.RawMessage;engineErr:=error(nil);ec,e:=engine.FromEnv();if e!=nil{engineErr=e}else{engineRows,engineErr=ec.ListInbounds()}
	  rows:=make([]map[string]any,0);for _,sub:=range snapshot.Subscriptions{if sub.ResellerID!=sess.resellerID{continue};row:=map[string]any{"token":sub.Token,"name":sub.Name,"createdAt":sub.CreatedAt,"status":"unavailable"};if engineErr==nil{inbound,client:=findSubscriptionClientInRows(engineRows,sub.InboundID,sub.Identity);if inbound==nil||client==nil{row["status"]="missing"}else{row["status"]=subscriptionStatus(inbound,client,time.Now());up,down:=subscriptionUsage(inbound,client);row["usedBytes"]=up+down;row["totalGB"]=numericValue(client["totalGB"]);row["expiryTime"]=numericValue(client["expiryTime"])}};rows=append(rows,row)};writeJSON(w,http.StatusOK,rows)
	 case http.MethodPost:
	  var in struct{Name string `json:"name"`;Content string `json:"content"`;InboundID int `json:"inboundId"`;Identity string `json:"identity"`}
	  if json.NewDecoder(http.MaxBytesReader(w,r.Body,64<<10)).Decode(&in)!=nil||strings.TrimSpace(in.Name)==""||len(in.Name)>100||len(strings.TrimSpace(in.Content))<8||len(in.Content)>48<<10||in.InboundID<=0||strings.TrimSpace(in.Identity)==""||strings.Contains(in.Identity,"/"){writeJSON(w,http.StatusBadRequest,response{"error":"invalid reseller subscription request"});return}
	  snapshot:=db.Snapshot();var profile *store.Reseller;owned:=false;for _,v:=range snapshot.Resellers{if v.ID==sess.resellerID{copy:=v;profile=&copy;break}};for _,v:=range snapshot.ResellerClients{if v.ResellerID==sess.resellerID&&v.InboundID==in.InboundID&&v.Identity==in.Identity{owned=true;break}}
	  if profile==nil||!profile.Enable||!owned{writeJSON(w,http.StatusForbidden,response{"error":"client is not owned by this reseller"});return}
	  ec,err:=engine.FromEnv();if err!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"error":"VPN engine is not configured"});return};inbound,client,err:=findSubscriptionClient(ec,in.InboundID,in.Identity);if err!=nil{writeJSON(w,http.StatusBadGateway,response{"error":"could not verify live VPN client"});return};if inbound==nil||client==nil||!subscriptionClientActive(inbound,client,time.Now()){writeJSON(w,http.StatusConflict,response{"error":"VPN client is missing, disabled or expired"});return}
	  raw:=make([]byte,24);if _,err:=rand.Read(raw);err!=nil{writeJSON(w,http.StatusInternalServerError,response{"error":"could not create subscription token"});return}
	  sub:=store.Subscription{Token:hex.EncodeToString(raw),Name:strings.TrimSpace(in.Name),Content:strings.TrimSpace(in.Content),InboundID:in.InboundID,Identity:in.Identity,ResellerID:sess.resellerID,CreatedAt:time.Now().UTC()}
	  if err:=db.Update(func(st *store.State)error{enabled:=false;for _,v:=range st.Resellers{if v.ID==sess.resellerID&&v.Enable{enabled=true;break}};if !enabled{return errors.New("reseller account is disabled")};for _,v:=range st.ResellerClients{if v.ResellerID==sess.resellerID&&v.InboundID==in.InboundID&&v.Identity==in.Identity{st.Subscriptions=append(st.Subscriptions,sub);return nil}};return os.ErrNotExist});err!=nil{writeJSON(w,http.StatusConflict,response{"error":"client ownership changed or reseller disabled; refresh and retry"});return}
	  writeJSON(w,http.StatusCreated,response{"token":sub.Token,"name":sub.Name,"createdAt":sub.CreatedAt})
	 default:writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"})
	 }
	})))
	mux.Handle("/api/v1/reseller/subscriptions/",auth.requireReseller(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
	 sess,ok:=auth.sessionForRequest(r);if !ok{writeJSON(w,http.StatusUnauthorized,response{"error":"session expired"});return};token:=strings.TrimPrefix(r.URL.Path,"/api/v1/reseller/subscriptions/");if token==""||strings.Contains(token,"/"){writeJSON(w,http.StatusBadRequest,response{"error":"invalid subscription token"});return};if r.Method!=http.MethodDelete{writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"});return}
	 removed:=false;err:=db.Update(func(st *store.State)error{next:=make([]store.Subscription,0,len(st.Subscriptions));for _,sub:=range st.Subscriptions{if sub.Token==token&&sub.ResellerID==sess.resellerID{removed=true;continue};next=append(next,sub)};st.Subscriptions=next;return nil});if err!=nil{writeJSON(w,http.StatusInternalServerError,response{"error":"could not revoke subscription"});return};if !removed{writeJSON(w,http.StatusNotFound,response{"error":"subscription not found"});return};writeJSON(w,http.StatusOK,response{"revoked":true})
	})))
	mux.Handle("/api/v1/reseller/clients/",auth.requireReseller(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
	 handleResellerClientMutation(w,r,db,auth)
	})))
	mux.Handle("/api/v1/resellers",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
	 switch r.Method{
	 case http.MethodGet:
	  rows:=make([]map[string]any,0);for _,v:=range db.Snapshot().Resellers{rows=append(rows,resellerPublicView(v))};writeJSON(w,http.StatusOK,rows)
	 case http.MethodPost:
	  var in struct{Username string `json:"username"`;Password string `json:"password"`;Nickname string `json:"nickname"`;Enable bool `json:"enable"`;Unlimited bool `json:"unlimited"`;AllowanceBytes int64 `json:"allowanceBytes"`;DaysPerGB int64 `json:"daysPerGb"`;MinCreateGB int64 `json:"minCreateGb"`;MinAddGB int64 `json:"minAddGb"`;AllowExternalProxy bool `json:"allowExternalProxy"`;InboundIDs []int `json:"inboundIds"`}
	  if json.NewDecoder(http.MaxBytesReader(w,r.Body,32<<10)).Decode(&in)!=nil||len(strings.TrimSpace(in.Username))<3||len(in.Username)>64||len(in.Password)<12||len(in.Password)>256||in.AllowanceBytes<0||in.DaysPerGB<0||in.MinCreateGB<0||in.MinAddGB<0{writeJSON(w,http.StatusBadRequest,response{"error":"invalid reseller profile or credentials"});return}
	  snapshot:=db.Snapshot();for _,v:=range snapshot.Resellers{if strings.EqualFold(v.Username,in.Username){writeJSON(w,http.StatusConflict,response{"error":"reseller username already exists"});return}};if snapshot.Admin!=nil&&strings.EqualFold(snapshot.Admin.Username,in.Username){writeJSON(w,http.StatusConflict,response{"error":"username is already used by the administrator"});return}
	  ids,err:=validateResellerInboundIDs(in.InboundIDs);if err!=nil{writeJSON(w,http.StatusBadRequest,response{"error":err.Error()});return}
	  salt:=randomHex(16);hash:=hex.EncodeToString(pbkdf2([]byte(in.Password),[]byte(salt),210000))
	  v:=store.Reseller{ID:newID(),Username:strings.TrimSpace(in.Username),Salt:salt,PasswordHash:hash,Nickname:strings.TrimSpace(in.Nickname),Enable:in.Enable,Unlimited:in.Unlimited,AllowanceBytes:in.AllowanceBytes,DaysPerGB:in.DaysPerGB,MinCreateGB:in.MinCreateGB,MinAddGB:in.MinAddGB,AllowExternalProxy:in.AllowExternalProxy,InboundIDs:ids,CreatedAt:time.Now().UTC()}
	  if err:=db.Update(func(st *store.State)error{for _,old:=range st.Resellers{if strings.EqualFold(old.Username,v.Username){return errors.New("reseller username already exists")}};st.Resellers=append(st.Resellers,v);return nil});err!=nil{writeJSON(w,http.StatusConflict,response{"error":err.Error()});return}
	  writeJSON(w,http.StatusCreated,resellerPublicView(v))
	 default:writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"})
	 }
	})))
	mux.Handle("/api/v1/resellers/",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
	 parts:=strings.Split(strings.TrimPrefix(r.URL.Path,"/api/v1/resellers/"),"/");if len(parts)<1||parts[0]==""{writeJSON(w,http.StatusBadRequest,response{"error":"invalid reseller id"});return}
	 id:=parts[0]
	 if len(parts)==2&&parts[1]=="recharge"{
	  if r.Method!=http.MethodPost{writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"});return}
	  var in struct{DeltaBytes int64 `json:"deltaBytes"`};if json.NewDecoder(http.MaxBytesReader(w,r.Body,4096)).Decode(&in)!=nil||in.DeltaBytes==0{writeJSON(w,http.StatusBadRequest,response{"error":"recharge delta must be non-zero bytes"});return}
	  var updated store.Reseller;err:=db.Update(func(st *store.State)error{for i:=range st.Resellers{if st.Resellers[i].ID!=id{continue};if in.DeltaBytes>0&&st.Resellers[i].AllowanceBytes>int64(^uint64(0)>>1)-in.DeltaBytes{return errors.New("allowance overflow")};next:=st.Resellers[i].AllowanceBytes+in.DeltaBytes;if next<st.Resellers[i].SpentBytes{next=st.Resellers[i].SpentBytes};if next<0{next=0};st.Resellers[i].AllowanceBytes=next;updated=st.Resellers[i];return nil};return os.ErrNotExist});if err!=nil{status:=http.StatusBadRequest;if errors.Is(err,os.ErrNotExist){status=http.StatusNotFound};writeJSON(w,status,response{"error":err.Error()});return};writeJSON(w,http.StatusOK,resellerPublicView(updated));return
	 }
	 if len(parts)!=1{writeJSON(w,http.StatusBadRequest,response{"error":"invalid reseller route"});return}
	 switch r.Method{
	 case http.MethodPatch:
	  var in struct{Password string `json:"password"`;Nickname string `json:"nickname"`;Enable *bool `json:"enable"`;Unlimited *bool `json:"unlimited"`;AllowanceBytes *int64 `json:"allowanceBytes"`;DaysPerGB *int64 `json:"daysPerGb"`;MinCreateGB *int64 `json:"minCreateGb"`;MinAddGB *int64 `json:"minAddGb"`;AllowExternalProxy *bool `json:"allowExternalProxy"`;InboundIDs *[]int `json:"inboundIds"`}
	  if json.NewDecoder(http.MaxBytesReader(w,r.Body,32<<10)).Decode(&in)!=nil{writeJSON(w,http.StatusBadRequest,response{"error":"invalid reseller update"});return}
	  var ids []int;var err error;if in.InboundIDs!=nil{ids,err=validateResellerInboundIDs(*in.InboundIDs);if err!=nil{writeJSON(w,http.StatusBadRequest,response{"error":err.Error()});return}}
	  var updated store.Reseller;err=db.Update(func(st *store.State)error{for i:=range st.Resellers{v:=&st.Resellers[i];if v.ID!=id{continue};if in.Password!=""{if len(in.Password)<12||len(in.Password)>256{return errors.New("password must be 12-256 characters")};v.Salt=randomHex(16);v.PasswordHash=hex.EncodeToString(pbkdf2([]byte(in.Password),[]byte(v.Salt),210000))};if in.Nickname!=""{v.Nickname=strings.TrimSpace(in.Nickname)};if in.Enable!=nil{v.Enable=*in.Enable};if in.Unlimited!=nil{v.Unlimited=*in.Unlimited};if in.AllowanceBytes!=nil{if *in.AllowanceBytes<0{return errors.New("allowance cannot be negative")};v.AllowanceBytes=*in.AllowanceBytes};if in.DaysPerGB!=nil{if *in.DaysPerGB<0{return errors.New("days per GB cannot be negative")};v.DaysPerGB=*in.DaysPerGB};if in.MinCreateGB!=nil{if *in.MinCreateGB<0{return errors.New("minimum create GB cannot be negative")};v.MinCreateGB=*in.MinCreateGB};if in.MinAddGB!=nil{if *in.MinAddGB<0{return errors.New("minimum add GB cannot be negative")};v.MinAddGB=*in.MinAddGB};if in.AllowExternalProxy!=nil{v.AllowExternalProxy=*in.AllowExternalProxy};if in.InboundIDs!=nil{v.InboundIDs=append([]int(nil),ids...)};updated=*v;return nil};return os.ErrNotExist});if err!=nil{status:=http.StatusBadRequest;if errors.Is(err,os.ErrNotExist){status=http.StatusNotFound};writeJSON(w,status,response{"error":err.Error()});return};writeJSON(w,http.StatusOK,resellerPublicView(updated))
	 case http.MethodDelete:
	  err:=db.Update(func(st *store.State)error{for _,owned:=range st.ResellerClients{if owned.ResellerID==id{return errors.New("reseller still owns VPN clients; delete or transfer them first")}};for i,v:=range st.Resellers{if v.ID==id{st.Resellers=append(st.Resellers[:i],st.Resellers[i+1:]...);return nil}};return os.ErrNotExist});if err!=nil{status:=http.StatusConflict;if errors.Is(err,os.ErrNotExist){status=http.StatusNotFound};writeJSON(w,status,response{"error":err.Error()});return};writeJSON(w,http.StatusOK,response{"deleted":true})
	 default:writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"})
	 }
	})))
	mux.Handle("GET /api/v1/resellers/inbounds",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
	 ec,err:=engine.FromEnv();if err!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"error":"VPN engine is not configured"});return};rows,err:=ec.ListInbounds();if err!=nil{writeJSON(w,http.StatusBadGateway,response{"error":"could not list VPN inbounds"});return};out:=make([]map[string]any,0,len(rows));for _,raw:=range rows{var v map[string]any;if json.Unmarshal(raw,&v)==nil{out=append(out,map[string]any{"id":numericValue(v["id"]),"name":v["remark"],"protocol":v["protocol"],"port":v["port"]})}};writeJSON(w,http.StatusOK,out)
	})))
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
	mux.HandleFunc("GET /api/v1/health/engine",func(w http.ResponseWriter,r *http.Request){remote:=r.RemoteAddr;if host,_,err:=net.SplitHostPort(remote);err==nil{remote=host};ip:=net.ParseIP(remote);if ip==nil||!ip.IsLoopback(){http.NotFound(w,r);return};ec,err:=engine.FromEnv();if err!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"ok":false,"engineConnected":false});return};if _,err=ec.ListInbounds();err!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"ok":false,"engineConnected":false});return};writeJSON(w,http.StatusOK,response{"ok":true,"engineConnected":true})})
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

	mux.Handle("/api/v1/engine/openconnect-certificates",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){if r.Method!=http.MethodPost{writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"});return};ec,err:=engine.FromEnv();if err!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"error":"real VPN engine is not configured"});return};out,err:=ec.GenerateOpenConnectCertificate();if err!=nil{writeJSON(w,http.StatusBadGateway,response{"error":err.Error()});return};w.Header().Set("Content-Type","application/json; charset=utf-8");_,_=w.Write(out)})))
	mux.Handle("/api/v1/engine/sstp-certificates",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){if r.Method!=http.MethodPost{writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"});return};ec,err:=engine.FromEnv();if err!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"error":"real VPN engine is not configured"});return};out,err:=ec.GenerateSSTPCertificate();if err!=nil{writeJSON(w,http.StatusBadGateway,response{"error":err.Error()});return};w.Header().Set("Content-Type","application/json; charset=utf-8");_,_=w.Write(out)})))
	mux.Handle("/api/v1/engine/ikev2-certificates",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){if r.Method!=http.MethodPost{writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"});return};ec,err:=engine.FromEnv();if err!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"error":"real VPN engine is not configured"});return};out,err:=ec.GenerateIKEv2Certificate();if err!=nil{writeJSON(w,http.StatusBadGateway,response{"error":err.Error()});return};w.Header().Set("Content-Type","application/json; charset=utf-8");_,_=w.Write(out)})))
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
	registerShopRoutes(mux,db,auth)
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
	if protocol=="vless"{query.Set("encryption","none");if flow:=stringValue(client["flow"]);flow!=""{query.Set("flow",flow)}}
	sni,fp:="", "chrome"
	if security=="tls"{tls:=objectValue(stream["tlsSettings"]);sni=stringValue(tls["serverName"]);if stringValue(tls["fingerprint"])!=""{fp=stringValue(tls["fingerprint"])};if alpn:=stringValue(tls["alpn"]);alpn!=""{query.Set("alpn",alpn)}}
	if security=="reality"{reality:=objectValue(stream["realitySettings"]);sni=stringValue(reality["serverName"]);if stringValue(reality["fingerprint"])!=""{fp=stringValue(reality["fingerprint"])};if key:=stringValue(reality["publicKey"]);key!=""{query.Set("pbk",key)};sid:=stringValue(reality["shortId"]);if sid==""{if ids,ok:=reality["shortIds"].([]any);ok&&len(ids)>0{sid=stringValue(ids[0])}};if sid!=""{query.Set("sid",sid)};if spx:=stringValue(reality["spiderX"]);spx!=""{query.Set("spx",spx)}}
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
	case "tuic":
		password:=stringValue(client["password"]);uuid:=stringValue(client["uuid"]);if uuid==""{uuid=identity};if uuid==""||password==""{return "",false};settings:=objectValue(inbound["settings"]);congestion:=stringValue(settings["congestion_control"]);if congestion==""{congestion="bbr"};q:=url.Values{"congestion_control":[]string{congestion},"udp_relay_mode":[]string{"native"},"alpn":[]string{"h3"}};if sni!=""{q.Set("sni",sni)}else{q.Set("sni",host)};return "tuic://"+url.QueryEscape(uuid)+":"+url.QueryEscape(password)+"@"+addr+"?"+q.Encode()+"#"+tag,true
	case "hysteria","hysteria2":
		password:=stringValue(client["password"]);if password==""{password=stringValue(client["auth"])};if password==""{password=identity};if password==""{return "",false};q:=url.Values{"insecure":[]string{"0"}};if sni!=""{q.Set("sni",sni)};settings:=objectValue(inbound["settings"]);if obfs:=stringValue(settings["obfs"]);obfs!=""{q.Set("obfs",obfs)};if obfsPass:=stringValue(settings["obfsPassword"]);obfsPass!=""{q.Set("obfs-password",obfsPass)};scheme:="hysteria2";if protocol=="hysteria"&&numericValue(settings["version"])==1{scheme="hysteria"};return scheme+"://"+url.QueryEscape(password)+"@"+addr+"/?"+q.Encode()+"#"+tag,true
	default:return "",false
	}
}
func objectValue(value any)map[string]any{
	switch v:=value.(type){case map[string]any:return v;case string:out:=map[string]any{};_ = json.Unmarshal([]byte(v),&out);return out;case json.RawMessage:out:=map[string]any{};_ = json.Unmarshal(v,&out);return out}
	return map[string]any{}
}

func resellerPublicView(v store.Reseller)map[string]any{
	available:=int64(0);if v.Unlimited{available=-1}else if v.AllowanceBytes>v.SpentBytes{available=v.AllowanceBytes-v.SpentBytes}
	return map[string]any{"id":v.ID,"username":v.Username,"nickname":v.Nickname,"enable":v.Enable,"unlimited":v.Unlimited,"allowanceBytes":v.AllowanceBytes,"spentBytes":v.SpentBytes,"availableBytes":available,"daysPerGb":v.DaysPerGB,"minCreateGb":v.MinCreateGB,"minAddGb":v.MinAddGB,"allowExternalProxy":v.AllowExternalProxy,"inboundIds":v.InboundIDs,"createdAt":v.CreatedAt}
}
func validateResellerInboundIDs(ids []int)([]int,error){
	if len(ids)==0{return []int{},nil}
	ec,err:=engine.FromEnv();if err!=nil{return nil,errors.New("VPN engine is required to validate assigned inbounds")};rows,err:=ec.ListInbounds();if err!=nil{return nil,errors.New("could not verify assigned inbounds: "+err.Error())}
	available:=map[int]bool{};for _,raw:=range rows{var v map[string]any;if json.Unmarshal(raw,&v)==nil{available[int(numericValue(v["id"]))]=true}}
	seen:=map[int]bool{};out:=make([]int,0,len(ids));for _,id:=range ids{if id<=0||!available[id]{return nil,errors.New("an assigned inbound does not exist")};if !seen[id]{seen[id]=true;out=append(out,id)}};return out,nil
}

func handleResellerCreateClient(w http.ResponseWriter,r *http.Request,db *store.Store,sess session){
	var in struct{InboundID int `json:"inboundId"`;Settings json.RawMessage `json:"settings"`}
	if json.NewDecoder(http.MaxBytesReader(w,r.Body,64<<10)).Decode(&in)!=nil||in.InboundID<=0||!json.Valid(in.Settings){writeJSON(w,http.StatusBadRequest,response{"error":"invalid reseller client request"});return}
	snapshot:=db.Snapshot();var profile *store.Reseller;for _,v:=range snapshot.Resellers{if v.ID==sess.resellerID{copy:=v;profile=&copy;break}}
	if profile==nil||!profile.Enable{writeJSON(w,http.StatusForbidden,response{"error":"reseller account is disabled"});return}
	if !containsInt(profile.InboundIDs,in.InboundID){writeJSON(w,http.StatusForbidden,response{"error":"inbound is not assigned to this reseller"});return}
	var settings map[string]any;if json.Unmarshal(in.Settings,&settings)!=nil{writeJSON(w,http.StatusBadRequest,response{"error":"client settings must be an object"});return}
	clients,ok:=settings["clients"].([]any);if !ok||len(clients)!=1{writeJSON(w,http.StatusBadRequest,response{"error":"exactly one client must be created at a time"});return}
	client,ok:=clients[0].(map[string]any);if !ok{writeJSON(w,http.StatusBadRequest,response{"error":"invalid client settings"});return}
	ec,err:=engine.FromEnv();if err!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"error":"VPN engine is not configured"});return}
	rows,err:=ec.ListInbounds();if err!=nil{writeJSON(w,http.StatusBadGateway,response{"error":"could not verify inbound"});return}
	var inboundRaw map[string]any
	for _,raw:=range rows{var v map[string]any;if json.Unmarshal(raw,&v)==nil&&int(numericValue(v["id"]))==in.InboundID{inboundRaw=v;break}}
	if inboundRaw==nil{writeJSON(w,http.StatusNotFound,response{"error":"inbound not found"});return}
	protocol:=stringValue(inboundRaw["protocol"]);identity:=clientIdentity(protocol,client);if identity==""{writeJSON(w,http.StatusBadRequest,response{"error":"client identity is missing for this protocol"});return}
	_,existing:=findSubscriptionClientInRows(rows,in.InboundID,identity);if existing!=nil{writeJSON(w,http.StatusConflict,response{"error":"client identity already exists"});return}
	if enabled,ok:=inboundRaw["enable"].(bool);ok&&!enabled{writeJSON(w,http.StatusConflict,response{"error":"inbound is disabled"});return}
	quota,err:=quotaBytes(client["totalGB"]);if err!=nil{writeJSON(w,http.StatusBadRequest,response{"error":err.Error()});return}

	email:=stringValue(client["email"]);if email==""{email=identity}
	owner:=store.ResellerClient{ResellerID:profile.ID,InboundID:in.InboundID,Identity:identity,Email:email,CreatedAt:time.Now().UTC()}
	var reservedQuote resellerledger.Quote
	err=db.Update(func(st *store.State)error{
		for i:=range st.Resellers{current:=&st.Resellers[i];if current.ID!=profile.ID{continue};if !current.Enable{return errors.New("reseller account is disabled")};if !containsInt(current.InboundIDs,in.InboundID){return errors.New("inbound assignment was removed; refresh and retry")}
			if quota==0&&!current.Unlimited{return errors.New("a limited reseller cannot create an unlimited client")}
			if !current.AllowExternalProxy{delete(client,"externalProxy")}
			if current.DaysPerGB>0{if quota<=0{return errors.New("days-per-GB requires a finite quota")};days:=float64(quota)/float64(resellerledger.GBToBytes(1))*float64(current.DaysPerGB);if math.IsNaN(days)||math.IsInf(days,0)||days>float64((int64(^uint64(0)>>1))/int64(24*time.Hour)){return errors.New("quota duration is too large")};client["expiryTime"]=time.Now().Add(time.Duration(days*float64(24*time.Hour))).UnixMilli()}
			q,e:=resellerledger.BuildQuote(resellerledger.Profile{AllowanceBytes:current.AllowanceBytes,SpentBytes:current.SpentBytes,Unlimited:current.Unlimited,MinCreateGB:current.MinCreateGB,MinAddGB:current.MinAddGB},resellerledger.Input{Create:true,NewTotal:quota});if e!=nil{return e}
			reservedQuote=q;owner.ChargedBytes=q.NewChargedBytes;current.SpentBytes=q.NewSpentBytes;st.ResellerClients=append(st.ResellerClients,owner);return nil}
		return os.ErrNotExist
	})
	if err!=nil{writeJSON(w,http.StatusConflict,response{"error":"could not reserve reseller balance: "+err.Error()});return}
	encoded,err:=json.Marshal(settings);if err!=nil{_ = db.Update(func(st *store.State)error{for i:=range st.Resellers{if st.Resellers[i].ID==profile.ID{st.Resellers[i].SpentBytes-=reservedQuote.DeltaBytes}};st.ResellerClients=removeResellerClient(st.ResellerClients,owner.ResellerID,owner.InboundID,owner.Identity);return nil});writeJSON(w,http.StatusBadRequest,response{"error":"could not encode client settings"});return}
	out,err:=ec.AddClient(in.InboundID,encoded)
	if err!=nil{
		_,liveClient,checkErr:=findSubscriptionClient(ec,in.InboundID,identity)
		if checkErr!=nil{writeJSON(w,http.StatusBadGateway,response{"error":"VPN client creation outcome is uncertain; reserved reseller balance was retained for reconciliation"});return}
		if liveClient==nil{_ = db.Update(func(st *store.State)error{for i:=range st.Resellers{if st.Resellers[i].ID==profile.ID{st.Resellers[i].SpentBytes-=reservedQuote.DeltaBytes;if st.Resellers[i].SpentBytes<0{st.Resellers[i].SpentBytes=0}}};st.ResellerClients=removeResellerClient(st.ResellerClients,owner.ResellerID,owner.InboundID,owner.Identity);return nil});writeJSON(w,http.StatusBadGateway,response{"error":"VPN engine rejected client creation: "+err.Error()});return}
		out,_=json.Marshal(map[string]any{"success":true,"reconciled":true})
	}
	w.Header().Set("Content-Type","application/json; charset=utf-8");w.WriteHeader(http.StatusCreated);_,_=w.Write(out)
}
func containsInt(values []int,want int)bool{for _,v:=range values{if v==want{return true}};return false}
func removeResellerClient(rows []store.ResellerClient,resellerID string,inboundID int,identity string)[]store.ResellerClient{out:=make([]store.ResellerClient,0,len(rows));for _,v:=range rows{if v.ResellerID==resellerID&&v.InboundID==inboundID&&v.Identity==identity{continue};out=append(out,v)};return out}
func quotaBytes(value any)(int64,error){n:=numericValue(value);if math.IsNaN(n)||math.IsInf(n,0)||n<0||n>float64(int64(^uint64(0)>>1))||math.Trunc(n)!=n{return 0,errors.New("client quota must be a non-negative integer byte count")};return int64(n),nil}

func handleResellerClientMutation(w http.ResponseWriter,r *http.Request,db *store.Store,auth *authManager){
	parts:=strings.Split(strings.TrimPrefix(r.URL.Path,"/api/v1/reseller/clients/"),"/")
	if len(parts)!=2||parts[0]==""||parts[1]==""{writeJSON(w,http.StatusBadRequest,response{"error":"expected inbound id and client identity"});return}
	inboundID,err:=strconv.Atoi(parts[0]);if err!=nil||inboundID<=0{writeJSON(w,http.StatusBadRequest,response{"error":"invalid inbound id"});return}
	identity,err:=url.PathUnescape(parts[1]);if err!=nil||identity==""||strings.Contains(identity,"/"){writeJSON(w,http.StatusBadRequest,response{"error":"invalid client identity"});return}
	sess,ok:=auth.sessionForRequest(r);if !ok{writeJSON(w,http.StatusUnauthorized,response{"error":"session expired"});return}
	snapshot:=db.Snapshot();var profile *store.Reseller;var owner *store.ResellerClient
	for _,v:=range snapshot.Resellers{if v.ID==sess.resellerID{copy:=v;profile=&copy;break}}
	for _,v:=range snapshot.ResellerClients{if v.ResellerID==sess.resellerID&&v.InboundID==inboundID&&v.Identity==identity{copy:=v;owner=&copy;break}}
	if profile==nil||!profile.Enable{writeJSON(w,http.StatusForbidden,response{"error":"reseller account is disabled"});return}
	if !containsInt(profile.InboundIDs,inboundID)||owner==nil{writeJSON(w,http.StatusNotFound,response{"error":"client not found in your account"});return}
	ec,err:=engine.FromEnv();if err!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"error":"VPN engine is not configured"});return}
	rows,err:=ec.ListInbounds();if err!=nil{writeJSON(w,http.StatusBadGateway,response{"error":"could not load live client"});return}
	inbound,client:=findSubscriptionClientInRows(rows,inboundID,identity);if inbound==nil||client==nil{writeJSON(w,http.StatusNotFound,response{"error":"VPN client no longer exists"});return}
	up,down:=subscriptionUsage(inbound,client);consumed:=int64(up+down);if owner.ConsumedBytes>consumed{consumed=owner.ConsumedBytes}
	oldQuota,err:=quotaBytes(client["totalGB"]);if err!=nil{writeJSON(w,http.StatusConflict,response{"error":"live client quota is invalid"});return}
	switch r.Method{
	case http.MethodDelete:
		out,err:=ec.DeleteClient(inboundID,identity);if err!=nil{_,stillExists,checkErr:=findSubscriptionClient(ec,inboundID,identity);if checkErr!=nil{writeJSON(w,http.StatusBadGateway,response{"error":"client deletion outcome is uncertain; reseller balance was retained for reconciliation"});return};if stillExists!=nil{writeJSON(w,http.StatusBadGateway,response{"error":"VPN engine rejected deletion: "+err.Error()});return};out,_=json.Marshal(map[string]any{"success":true,"reconciled":true})}
		var refunded int64
		err=db.Update(func(st *store.State)error{
			var currentProfile *store.Reseller;for i:=range st.Resellers{if st.Resellers[i].ID==sess.resellerID{currentProfile=&st.Resellers[i];break}}
			if currentProfile==nil{return os.ErrNotExist}
			for i,v:=range st.ResellerClients{if v.ResellerID!=sess.resellerID||v.InboundID!=inboundID||v.Identity!=identity{continue}
				used:=consumed;if v.ConsumedBytes>used{used=v.ConsumedBytes}
				q,e:=resellerledger.BuildQuote(resellerledger.Profile{AllowanceBytes:currentProfile.AllowanceBytes,SpentBytes:currentProfile.SpentBytes,Unlimited:currentProfile.Unlimited},resellerledger.Input{Delete:true,OldCharged:v.ChargedBytes,Consumed:used});if e!=nil{return e}
				refunded=q.RefundBytes;currentProfile.SpentBytes=q.NewSpentBytes;st.ResellerClients=append(st.ResellerClients[:i],st.ResellerClients[i+1:]...);return nil
			}
			return os.ErrNotExist
		})
		if err!=nil{writeJSON(w,http.StatusInternalServerError,response{"error":"client was deleted but balance reconciliation failed; contact administrator"});return}
		writeJSON(w,http.StatusOK,response{"deleted":true,"refundedBytes":refunded,"engine":out})
	case http.MethodPatch:
		var input struct{Settings json.RawMessage `json:"settings"`}
		if json.NewDecoder(http.MaxBytesReader(w,r.Body,64<<10)).Decode(&input)!=nil||!json.Valid(input.Settings){writeJSON(w,http.StatusBadRequest,response{"error":"invalid client update settings"});return}
		var settings map[string]any;if json.Unmarshal(input.Settings,&settings)!=nil{writeJSON(w,http.StatusBadRequest,response{"error":"settings must be an object"});return}
		clients,ok:=settings["clients"].([]any);if !ok||len(clients)!=1{writeJSON(w,http.StatusBadRequest,response{"error":"exactly one client must be updated"});return}
		updatedClient,ok:=clients[0].(map[string]any);if !ok{writeJSON(w,http.StatusBadRequest,response{"error":"invalid client settings"});return}
		newQuota,err:=quotaBytes(updatedClient["totalGB"]);if err!=nil{writeJSON(w,http.StatusBadRequest,response{"error":err.Error()});return}
		newIdentity:=clientIdentity(stringValue(inbound["protocol"]),updatedClient);if newIdentity==""||strings.Contains(newIdentity,"/"){writeJSON(w,http.StatusBadRequest,response{"error":"updated client identity is invalid"});return}
		if newIdentity!=identity{if _,duplicate:=findSubscriptionClientInRows(rows,inboundID,newIdentity);duplicate!=nil{writeJSON(w,http.StatusConflict,response{"error":"client identity already exists"});return}}
		newEmail:=stringValue(updatedClient["email"]);if newEmail==""{newEmail=newIdentity}
		var reservedQuote resellerledger.Quote
		err=db.Update(func(st *store.State)error{
			var currentProfile *store.Reseller;for i:=range st.Resellers{if st.Resellers[i].ID==sess.resellerID{currentProfile=&st.Resellers[i];break}}
			if currentProfile==nil||!currentProfile.Enable{return errors.New("reseller account is disabled")}
			if !containsInt(currentProfile.InboundIDs,inboundID){return errors.New("inbound assignment was removed; refresh and retry")}
			if !currentProfile.AllowExternalProxy{delete(updatedClient,"externalProxy")}
			if currentProfile.DaysPerGB>0{
				if newQuota==0{return errors.New("days-per-GB requires a finite quota")}
				base:=time.Now().UnixMilli();oldExpiry:=int64(numericValue(client["expiryTime"]));if oldExpiry>base{base=oldExpiry}
				deltaGB:=float64(newQuota-oldQuota)/float64(resellerledger.GBToBytes(1));deltaDays:=deltaGB*float64(currentProfile.DaysPerGB)
				deltaMillis:=deltaDays*float64(24*time.Hour)/float64(time.Millisecond);if math.IsNaN(deltaMillis)||math.IsInf(deltaMillis,0)||math.Abs(deltaMillis)>float64(int64(^uint64(0)>>1)-base){return errors.New("quota duration is too large")}
				expiry:=base+int64(deltaMillis);if expiry<time.Now().UnixMilli(){expiry=time.Now().UnixMilli()};updatedClient["expiryTime"]=expiry
			}
			for i:=range st.ResellerClients{v:=&st.ResellerClients[i];if v.ResellerID!=sess.resellerID||v.InboundID!=inboundID||v.Identity!=identity{continue}
				if v.ChargedBytes!=owner.ChargedBytes{return errors.New("client balance changed; refresh and retry")}
				if v.ConsumedBytes>consumed{consumed=v.ConsumedBytes}
				q,e:=resellerledger.BuildQuote(resellerledger.Profile{AllowanceBytes:currentProfile.AllowanceBytes,SpentBytes:currentProfile.SpentBytes,Unlimited:currentProfile.Unlimited,MinCreateGB:currentProfile.MinCreateGB,MinAddGB:currentProfile.MinAddGB},resellerledger.Input{OldTotal:oldQuota,NewTotal:newQuota,OldCharged:v.ChargedBytes,Consumed:consumed});if e!=nil{return e}
				reservedQuote=q;currentProfile.SpentBytes=q.NewSpentBytes;v.Identity=newIdentity;v.Email=newEmail;v.ChargedBytes=q.NewChargedBytes;v.ConsumedBytes=consumed;return nil
			}
			return os.ErrNotExist
		})
		if err!=nil{writeJSON(w,http.StatusConflict,response{"error":"could not reserve reseller balance: "+err.Error()});return}
		encoded,err:=json.Marshal(settings);if err!=nil{writeJSON(w,http.StatusBadRequest,response{"error":"could not encode client settings"});return}
		out,err:=ec.UpdateClient(inboundID,identity,encoded)
		if err!=nil{
			_,liveClient,checkErr:=findSubscriptionClient(ec,inboundID,newIdentity)
			if checkErr!=nil{writeJSON(w,http.StatusBadGateway,response{"error":"VPN client update outcome is uncertain; reserved reseller balance was retained for reconciliation"});return}
			applied:=liveClient!=nil;if applied{for _,key:=range []string{"id","uuid","email","enable","totalGB","expiryTime","limitIp","method","flow","password","auth"}{expected,exists:=updatedClient[key];if !exists{continue};actual,ok:=liveClient[key];if !ok||!reflect.DeepEqual(expected,actual){applied=false;break}}}
			if !applied{_ = db.Update(func(st *store.State)error{for i:=range st.Resellers{if st.Resellers[i].ID==sess.resellerID{st.Resellers[i].SpentBytes-=reservedQuote.DeltaBytes;if st.Resellers[i].SpentBytes<0{st.Resellers[i].SpentBytes=0}}};for i:=range st.ResellerClients{v:=&st.ResellerClients[i];if v.ResellerID==sess.resellerID&&v.InboundID==inboundID&&v.Identity==newIdentity{v.Identity=identity;v.Email=owner.Email;v.ChargedBytes=owner.ChargedBytes;v.ConsumedBytes=owner.ConsumedBytes}};return nil});writeJSON(w,http.StatusBadGateway,response{"error":"VPN engine rejected client update; reseller balance reservation was rolled back: "+err.Error()});return}
			out,_=json.Marshal(map[string]any{"success":true,"reconciled":true})
		}
		w.Header().Set("Content-Type","application/json; charset=utf-8");_,_=w.Write(out)
	default:writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"})
	}
}

type nativeSubscriptionResult struct{Content,ContentType,Filename,QRText,Details string}
func inboundSettingsMap(inbound map[string]any)map[string]any{out:=map[string]any{};switch v:=inbound["settings"].(type){case string:_=json.Unmarshal([]byte(v),&out);case map[string]any:out=v};return out}
func nativeConfigRows(raw json.RawMessage)([]map[string]any,error){var rows []map[string]any;if err:=json.Unmarshal(raw,&rows);err!=nil{return nil,err};if len(rows)==0{return nil,errors.New("engine returned no client configuration")};return rows,nil}
func renderNativeSubscription(ec *engine.Client,inbound,client map[string]any,inboundID int,identity,host string)(nativeSubscriptionResult,error){
 protocol:=strings.ToLower(stringValue(inbound["protocol"]));settings:=inboundSettingsMap(inbound);email:=stringValue(client["email"]);if email==""{email=identity}
 switch protocol{
 case "openvpn":
  raw,err:=ec.GetOpenVPNConfig(inboundID,"udp",host);if err!=nil{raw,err=ec.GetOpenVPNConfig(inboundID,"tcp",host)};if err!=nil{return nativeSubscriptionResult{},err};return nativeSubscriptionResult{Content:string(raw),ContentType:"application/x-openvpn-profile",Filename:"amin-client.ovpn",Details:"Username: "+stringValue(client["id"])+"\nPassword: "+stringValue(client["password"])},nil
 case "wg-c","awg","wireguard":
  var raw json.RawMessage;var err error
  switch protocol{case "wg-c":raw,err=ec.GetWGCConfigs(inboundID,email,host);case "awg":raw,err=ec.GetAWGConfigs(inboundID,email,host);default:raw,err=ec.GetWireguardXrayConfigs(inboundID,email,host)}
  if err!=nil{return nativeSubscriptionResult{},err};rows,err:=nativeConfigRows(raw);if err!=nil{return nativeSubscriptionResult{},err};cfg:=stringValue(rows[0]["config"]);if cfg==""{return nativeSubscriptionResult{},errors.New("engine returned an empty WireGuard config")};return nativeSubscriptionResult{Content:cfg,ContentType:"text/plain; charset=utf-8",Filename:"amin-client.conf",QRText:cfg},nil
 case "gre":
  raw,err:=ec.GetGREConfigs(inboundID,email,host);if err!=nil{return nativeSubscriptionResult{},err};rows,err:=nativeConfigRows(raw);if err!=nil{return nativeSubscriptionResult{},err};cfg:=stringValue(rows[0]["config"]);if cfg==""{cfg=stringValue(rows[0]["configMikrotik"])+"\n\n"+stringValue(rows[0]["configLinux"])};return nativeSubscriptionResult{Content:cfg,ContentType:"text/plain; charset=utf-8",Filename:"amin-gre-setup.txt"},nil
 case "ssh":
  raw,err:=ec.GetSSHConfigs(inboundID,email,host);if err!=nil{return nativeSubscriptionResult{},err};rows,err:=nativeConfigRows(raw);if err!=nil{return nativeSubscriptionResult{},err};singbox:=stringValue(rows[0]["singbox"]);plain:=stringValue(rows[0]["plain"]);link:=stringValue(rows[0]["link"]);content:=singbox;if content==""{content=plain};if content==""{return nativeSubscriptionResult{},errors.New("engine returned an empty SSH config")};if plain!=""{content+="\n\n"+plain};return nativeSubscriptionResult{Content:content,ContentType:"text/plain; charset=utf-8",Filename:"amin-ssh-config.txt",QRText:link},nil
 case "mtproto":
  secret:=stringValue(client["secret"]);if secret==""{return nativeSubscriptionResult{},errors.New("MTProto secret is missing")};port:=int(numericValue(inbound["port"]));link:="tg://proxy?server="+url.QueryEscape(host)+"&port="+strconv.Itoa(port)+"&secret="+url.QueryEscape(secret);return nativeSubscriptionResult{Content:link,ContentType:"text/plain; charset=utf-8",Filename:"amin-mtproto-link.txt",QRText:link},nil
 case "l2tp","pptp","openconnect","sstp","ikev2":
  username:=stringValue(client["id"]);if username==""{username=email};password:=stringValue(client["password"]);port:=int(numericValue(inbound["port"]));var b strings.Builder
  b.WriteString("AMIN VPN connection details\n");b.WriteString("Protocol: "+strings.ToUpper(protocol)+"\n");b.WriteString("Server: "+host+"\n");b.WriteString("Port: "+strconv.Itoa(port)+"\n");b.WriteString("Username: "+username+"\n");b.WriteString("Password: "+password+"\n")
  if protocol=="l2tp"{if ipsec,ok:=settings["ipsecEnable"].(bool);ok&&ipsec{b.WriteString("IPsec PSK: "+stringValue(settings["ipsecPsk"])+"\n")}}
  if protocol=="ikev2"{remoteID:=stringValue(settings["serverAddr"]);if remoteID==""{if raw,e:=ec.GetIKEv2RemoteID(inboundID,host);e==nil{var v map[string]any;_=json.Unmarshal(raw,&v);remoteID=stringValue(v["remoteId"])}};b.WriteString("Authentication: "+stringValue(settings["authMode"])+"\n");b.WriteString("Remote ID: "+remoteID+"\n");b.WriteString("NAT-T Port: "+strconv.Itoa(int(numericValue(settings["nattPort"])))+"\n")}
  if ca:=stringValue(settings["caCert"]);ca!=""{b.WriteString("\nCA Certificate (PEM):\n"+ca+"\n")}
  if cert:=stringValue(settings["certificate"]);cert!=""{b.WriteString("\nServer Certificate (PEM):\n"+cert+"\n")}
  return nativeSubscriptionResult{Content:b.String(),ContentType:"text/plain; charset=utf-8",Filename:"amin-vpn-connection.txt"},nil
 default:return nativeSubscriptionResult{},fmt.Errorf("native subscription export is not implemented for protocol %s",protocol)
 }
}
func isNativeSubscriptionProtocol(protocol string)bool{switch strings.ToLower(protocol){case "openvpn","wg-c","awg","wireguard","gre","ssh","mtproto","l2tp","pptp","openconnect","sstp","ikev2":return true};return false}
func subscriptionRequestHost(r *http.Request)string{if host:=shopPublicURLHost();host!=""{return host};return r.Host}
func humanBytes(value float64)string{if value<0||math.IsNaN(value)||math.IsInf(value,0){return "—"};units:=[]string{"B","KB","MB","GB","TB","PB"};i:=0;for value>=1024&&i<len(units)-1{value/=1024;i++};return strconv.FormatFloat(value,'f',1,64)+" "+units[i]}
const subscriptionPageHTML=`<!doctype html><html lang="fa" dir="rtl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="theme-color" content="#050817"><title>AMIN VPN Subscription</title><style>
*{box-sizing:border-box}body{margin:0;min-height:100vh;background:radial-gradient(ellipse at 15% 0,#12315c 0,transparent 45%),radial-gradient(ellipse at 90% 80%,#38134c 0,transparent 40%),#040713;color:#eff7ff;font-family:Tahoma,Arial,sans-serif;display:grid;place-items:center;padding:22px}.wrap{width:min(820px,100%);border:1px solid #35dfff66;border-radius:26px;background:linear-gradient(145deg,#101d36f2,#070d1df5);box-shadow:0 0 70px #00d9ff22,0 30px 90px #000b;padding:clamp(20px,4vw,38px)}.brand{font-size:12px;letter-spacing:3px;color:#00e5ff;font-weight:900}.brand b{color:#ff46d2}.head{display:flex;justify-content:space-between;align-items:flex-start;gap:15px;margin:18px 0 25px}.head h1{font-size:clamp(22px,4vw,34px);margin:0 0 8px}.muted{color:#9cb0d0;font-size:12px;line-height:1.9}.badge{border:1px solid #00e9a477;color:#5df4bd;background:#00e9a411;border-radius:22px;padding:8px 13px;font-size:11px;white-space:nowrap}.grid{display:grid;grid-template-columns:repeat(3,1fr);gap:12px}.stat{padding:16px;border:1px solid #3a5b8866;border-radius:15px;background:#071328}.stat small{display:block;color:#9eb3d2;font-size:10px;margin-bottom:9px}.stat strong{font-size:15px;color:#fff;overflow-wrap:anywhere}.bar{height:8px;border-radius:10px;background:#1a2a45;margin-top:12px;overflow:hidden}.bar i{display:block;height:100%;width:{{.UsagePercent}}%;background:linear-gradient(90deg,#00e5ff,#9a55ff,#ff42c9);box-shadow:0 0 15px #00d9ff}.actions{display:flex;gap:10px;flex-wrap:wrap;margin:24px 0}.btn{border:1px solid #48eaff88;border-radius:11px;padding:12px 17px;color:#fff;background:linear-gradient(110deg,#087eaa,#5846b8);font-weight:700;cursor:pointer}.btn.alt{background:#101f39;border-color:#516b91}.body{display:grid;grid-template-columns:220px minmax(0,1fr);gap:18px;align-items:center}.qr{min-height:220px;display:grid;place-items:center;background:#fff;border-radius:16px;padding:10px}.qr canvas,.qr img{max-width:100%;height:auto}.config{width:100%;min-height:115px;background:#030a18;color:#b9e8ff;border:1px solid #2e5b7b;border-radius:12px;padding:12px;direction:ltr;text-align:left;resize:vertical;font:11px monospace}.url{display:block;direction:ltr;text-align:left;overflow-wrap:anywhere;color:#80eaff;font-size:11px;margin-top:10px}.details{white-space:pre-wrap;overflow-wrap:anywhere;background:#030a18;color:#b9e8ff;border:1px solid #2e5b7b;border-radius:12px;padding:12px;font:11px monospace;max-height:240px;overflow:auto}.foot{border-top:1px solid #2d4566;margin-top:25px;padding-top:16px;color:#6f88aa;font-size:10px;text-align:center}@media(max-width:620px){.grid{grid-template-columns:1fr}.body{grid-template-columns:1fr}.qr{width:220px;margin:auto}.head{flex-direction:column}}
</style></head><body><main class="wrap"><div class="brand">AMIN <b>VPN</b> · LIVE SUBSCRIPTION</div><div class="head"><div><h1>{{.Name}}</h1><div class="muted">اشتراک امن شما از پنل AMIN مدیریت می‌شود. برای دریافت آخرین تنظیمات، لینک اشتراک را در کلاینت VPN به‌روزرسانی کنید.</div></div><span class="badge">{{.Status}}</span></div><section class="grid"><article class="stat"><small>پروتکل</small><strong>{{if .Protocol}}{{.Protocol}}{{else}}—{{end}}</strong></article><article class="stat"><small>مصرف ترافیک</small><strong>{{.Usage}} / {{.Quota}}</strong>{{if .HasUsage}}<div class="bar"><i></i></div>{{end}}</article><article class="stat"><small>تاریخ انقضا</small><strong>{{.Expiry}}</strong></article></section><div class="actions"><button class="btn" id="copy-url">کپی لینک اشتراک</button><button class="btn alt" id="copy-config">کپی کانفیگ</button></div><section class="body"><div id="qr" class="qr"></div><div><label class="muted">لینک اشتراک</label><a class="url" href="{{.URL}}" download="{{.Filename}}">{{.URL}}</a>{{if .Details}}<pre class="details">{{.Details}}</pre>{{end}}<textarea id="config" class="config" readonly>{{.Config}}</textarea></div></section><div class="foot">AMIN PANEL · لینک را محرمانه نگه دارید · با هر به‌روزرسانی، وضعیت واقعی حساب بررسی می‌شود</div></main><script src="/qrcode.min.js"></script><script>const url={{printf "%q" .URL}},qrText={{printf "%q" .QRText}},config=document.getElementById("config").value;try{if(typeof QRCode==="function")new QRCode(document.getElementById("qr"),{text:qrText,width:200,height:200,colorDark:"#071226",colorLight:"#ffffff"});else document.getElementById("qr").textContent="QR در دسترس نیست"}catch(e){}async function copy(v,b){try{await navigator.clipboard.writeText(v);b.textContent="کپی شد"}catch(e){b.textContent="کپی ناموفق بود"}}document.getElementById("copy-url").onclick=e=>copy(url,e.currentTarget);document.getElementById("copy-config").onclick=e=>copy(config,e.currentTarget)</script></body></html>`
