package httpapi

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/amiinnoriizade-lang/amin-panel/internal/engine"
	"github.com/amiinnoriizade-lang/amin-panel/internal/store"
)

func registerShopRoutes(mux *http.ServeMux, db *store.Store, auth *authManager) {
	mux.Handle("GET /api/v1/shop/bot/plans", shopBotAuth(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		rows:=make([]store.ShopPlan,0);for _,p:=range db.Snapshot().ShopPlans{if p.Enabled{rows=append(rows,p)}};writeJSON(w,http.StatusOK,rows)
	})))
	mux.Handle("POST /api/v1/shop/bot/orders", shopBotAuth(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		var in struct{TelegramUserID int64 `json:"telegramUserId"`;TelegramUsername string `json:"telegramUsername"`;PlanID string `json:"planId"`;ClientName string `json:"clientName"`}
		if json.NewDecoder(http.MaxBytesReader(w,r.Body,16<<10)).Decode(&in)!=nil||in.TelegramUserID<=0||strings.TrimSpace(in.PlanID)==""||len(strings.TrimSpace(in.ClientName))<2||len(in.ClientName)>80{writeJSON(w,http.StatusBadRequest,response{"error":"invalid Telegram order request"});return}
		snapshot:=db.Snapshot();var plan *store.ShopPlan;for _,p:=range snapshot.ShopPlans{if p.ID==in.PlanID&&p.Enabled{copy:=p;plan=&copy;break}};if plan==nil{writeJSON(w,http.StatusNotFound,response{"error":"plan is unavailable"});return}
		for _,old:=range snapshot.ShopOrders{if old.TelegramUserID==in.TelegramUserID&&old.PlanID==plan.ID&&(old.Status=="awaiting_receipt"||old.Status=="awaiting_review"||old.Status=="provisioning"||old.Status=="provisioning_failed"){writeJSON(w,http.StatusConflict,response{"error":"you already have an unfinished order","orderId":old.ID,"status":old.Status});return}}
		order:=store.ShopOrder{ID:newID(),TelegramUserID:in.TelegramUserID,TelegramUsername:strings.TrimSpace(in.TelegramUsername),ClientName:strings.TrimSpace(in.ClientName),PlanID:plan.ID,PlanName:plan.Name,Protocol:plan.Protocol,InboundID:plan.InboundID,QuotaBytes:plan.QuotaBytes,DurationDays:plan.DurationDays,PriceMinor:plan.PriceMinor,Currency:plan.Currency,Status:"awaiting_receipt",CreatedAt:time.Now().UTC(),UpdatedAt:time.Now().UTC()}
		var duplicate *store.ShopOrder;err:=db.Update(func(st *store.State)error{for _,old:=range st.ShopOrders{if old.TelegramUserID==in.TelegramUserID&&old.PlanID==plan.ID&&(old.Status=="awaiting_receipt"||old.Status=="awaiting_review"||old.Status=="provisioning"||old.Status=="provisioning_failed"){copy:=old;duplicate=&copy;return errors.New("unfinished order already exists")}};for _,p:=range st.ShopPlans{if p.ID==plan.ID&&p.Enabled{st.ShopOrders=append(st.ShopOrders,order);return nil}};return errors.New("plan was disabled; refresh and retry")});if err!=nil{if duplicate!=nil{writeJSON(w,http.StatusConflict,response{"error":"you already have an unfinished order","orderId":duplicate.ID,"status":duplicate.Status});return};writeJSON(w,http.StatusConflict,response{"error":err.Error()});return}
		writeJSON(w,http.StatusCreated,map[string]any{"orderId":order.ID,"status":order.Status,"planName":order.PlanName,"priceMinor":order.PriceMinor,"currency":order.Currency})
	})))
	mux.Handle("GET /api/v1/shop/bot/orders/{id}",shopBotAuth(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		id:=r.PathValue("id");userID,_:=strconv.ParseInt(r.URL.Query().Get("telegramUserId"),10,64);for _,o:=range db.Snapshot().ShopOrders{if o.ID==id{if userID<=0||o.TelegramUserID!=userID{writeJSON(w,http.StatusNotFound,response{"error":"order not found"});return};out:=map[string]any{"orderId":o.ID,"status":o.Status,"planName":o.PlanName,"priceMinor":o.PriceMinor,"currency":o.Currency,"error":o.Error,"rejectionReason":o.RejectionReason};if o.Status=="delivered"&&o.SubscriptionToken!=""{out["subscriptionPath"]="/sub/"+o.SubscriptionToken;out["subscriptionUrl"]=shopPublicURL()+"/sub/"+o.SubscriptionToken};writeJSON(w,http.StatusOK,out);return}};writeJSON(w,http.StatusNotFound,response{"error":"order not found"})
	})))
	mux.Handle("POST /api/v1/shop/bot/orders/{id}/receipt",shopBotAuth(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		id:=r.PathValue("id");var in struct{TelegramUserID int64 `json:"telegramUserId"`;FileID string `json:"fileId"`;Caption string `json:"caption"`}
		if json.NewDecoder(http.MaxBytesReader(w,r.Body,16<<10)).Decode(&in)!=nil||in.TelegramUserID<=0||strings.TrimSpace(in.FileID)==""||len(in.FileID)>2048{writeJSON(w,http.StatusBadRequest,response{"error":"receipt file id and Telegram user are required"});return}
		found:=false;err:=db.Update(func(st *store.State)error{for i:=range st.ShopOrders{o:=&st.ShopOrders[i];if o.ID!=id{continue};if o.TelegramUserID!=in.TelegramUserID{return errors.New("order does not belong to this Telegram user")};if o.Status!="awaiting_receipt"&&o.Status!="awaiting_review"{return fmt.Errorf("order cannot accept a receipt in status %s",o.Status)};o.ReceiptFileID=strings.TrimSpace(in.FileID);o.ReceiptCaption=strings.TrimSpace(in.Caption);o.Status="awaiting_review";o.UpdatedAt=time.Now().UTC();found=true;return nil};return os.ErrNotExist})
		if err!=nil{status:=http.StatusConflict;if errors.Is(err,os.ErrNotExist){status=http.StatusNotFound};writeJSON(w,status,response{"error":err.Error()});return};if !found{writeJSON(w,http.StatusNotFound,response{"error":"order not found"});return};writeJSON(w,http.StatusOK,response{"status":"awaiting_review"})
	})))
	mux.Handle("GET /api/v1/shop/plans",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){writeJSON(w,http.StatusOK,db.Snapshot().ShopPlans)})))
	mux.Handle("POST /api/v1/shop/plans",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		var in store.ShopPlan
		if json.NewDecoder(http.MaxBytesReader(w,r.Body,24<<10)).Decode(&in)!=nil||len(strings.TrimSpace(in.Name))<2||len(in.Name)>80||in.InboundID<=0||in.QuotaBytes<=0||in.DurationDays<=0||in.PriceMinor<0||!validShopCurrency(in.Currency)||in.DurationDays>36500||in.QuotaBytes>109951162777600||!shopProtocolSupported(in.Protocol){writeJSON(w,http.StatusBadRequest,response{"error":"invalid shop plan; only protocols with verified subscription link generation can be sold"});return}
		ec,err:=engine.FromEnv();if err!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"error":"VPN engine is not configured"});return};rows,err:=ec.ListInbounds();if err!=nil{writeJSON(w,http.StatusBadGateway,response{"error":"could not verify plan inbound"});return}
		var inbound map[string]any;for _,raw:=range rows{var v map[string]any;if json.Unmarshal(raw,&v)==nil&&int(numericValue(v["id"]))==in.InboundID{inbound=v;break}}
		if inbound==nil||strings.ToLower(stringValue(inbound["protocol"]))!=canonicalShopProtocol(in.Protocol){writeJSON(w,http.StatusConflict,response{"error":"plan protocol does not match the selected inbound"});return};if enabled,ok:=inbound["enable"].(bool);ok&&!enabled{writeJSON(w,http.StatusConflict,response{"error":"cannot sell a plan on a disabled inbound"});return}
		in.ID=newID();in.Name=strings.TrimSpace(in.Name);in.Description=strings.TrimSpace(in.Description);in.Protocol=canonicalShopProtocol(in.Protocol);in.Currency=strings.ToUpper(strings.TrimSpace(in.Currency));in.Enabled=true;in.CreatedAt=time.Now().UTC()
		if err:=db.Update(func(st *store.State)error{st.ShopPlans=append(st.ShopPlans,in);return nil});err!=nil{writeJSON(w,http.StatusInternalServerError,response{"error":"could not save shop plan"});return};writeJSON(w,http.StatusCreated,in)
	})))
	mux.Handle("PATCH /api/v1/shop/plans/{id}",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		id:=r.PathValue("id");var in struct{Name *string `json:"name"`;Description *string `json:"description"`;QuotaBytes *int64 `json:"quotaBytes"`;DurationDays *int64 `json:"durationDays"`;PriceMinor *int64 `json:"priceMinor"`;Enabled *bool `json:"enabled"`}
		if json.NewDecoder(http.MaxBytesReader(w,r.Body,16<<10)).Decode(&in)!=nil{writeJSON(w,http.StatusBadRequest,response{"error":"invalid plan update"});return}
		var out store.ShopPlan;err:=db.Update(func(st *store.State)error{for i:=range st.ShopPlans{p:=&st.ShopPlans[i];if p.ID!=id{continue};if in.Name!=nil{if len(strings.TrimSpace(*in.Name))<2||len(*in.Name)>80{return errors.New("invalid plan name")};p.Name=strings.TrimSpace(*in.Name)};if in.Description!=nil{p.Description=strings.TrimSpace(*in.Description)};if in.QuotaBytes!=nil{if *in.QuotaBytes<=0{return errors.New("quota must be positive")};p.QuotaBytes=*in.QuotaBytes};if in.DurationDays!=nil{if *in.DurationDays<=0{return errors.New("duration must be positive")};p.DurationDays=*in.DurationDays};if in.PriceMinor!=nil{if *in.PriceMinor<0{return errors.New("price cannot be negative")};p.PriceMinor=*in.PriceMinor};if in.Enabled!=nil{p.Enabled=*in.Enabled};out=*p;return nil};return os.ErrNotExist});if err!=nil{status:=http.StatusBadRequest;if errors.Is(err,os.ErrNotExist){status=http.StatusNotFound};writeJSON(w,status,response{"error":err.Error()});return};writeJSON(w,http.StatusOK,out)
	})))
	mux.Handle("GET /api/v1/shop/orders",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){rows:=make([]map[string]any,0);for _,o:=range db.Snapshot().ShopOrders{rows=append(rows,shopOrderAdminView(o))};writeJSON(w,http.StatusOK,rows)})))
	mux.Handle("POST /api/v1/shop/orders/{id}/approve",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){approveShopOrder(w,r,db)})))
	mux.Handle("POST /api/v1/shop/orders/{id}/reject",auth.require(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		id:=r.PathValue("id");var in struct{Reason string `json:"reason"`};if json.NewDecoder(http.MaxBytesReader(w,r.Body,8<<10)).Decode(&in)!=nil||len(in.Reason)>500{writeJSON(w,http.StatusBadRequest,response{"error":"invalid rejection reason"});return}
		var out store.ShopOrder;err:=db.Update(func(st *store.State)error{for i:=range st.ShopOrders{o:=&st.ShopOrders[i];if o.ID!=id{continue};if o.Status!="awaiting_review"&&o.Status!="awaiting_receipt"{return errors.New("order cannot be rejected in its current state")};o.Status="rejected";o.RejectionReason=strings.TrimSpace(in.Reason);o.UpdatedAt=time.Now().UTC();out=*o;return nil};return os.ErrNotExist});if err!=nil{writeJSON(w,http.StatusConflict,response{"error":err.Error()});return};writeJSON(w,http.StatusOK,shopOrderAdminView(out))
	})))
}

func shopOrderAdminView(o store.ShopOrder)map[string]any{return map[string]any{"id":o.ID,"telegramUserId":o.TelegramUserID,"telegramUsername":o.TelegramUsername,"clientName":o.ClientName,"planId":o.PlanID,"planName":o.PlanName,"protocol":o.Protocol,"inboundId":o.InboundID,"quotaBytes":o.QuotaBytes,"durationDays":o.DurationDays,"priceMinor":o.PriceMinor,"currency":o.Currency,"status":o.Status,"receiptFileId":o.ReceiptFileID,"receiptCaption":o.ReceiptCaption,"subscriptionToken":o.SubscriptionToken,"error":o.Error,"rejectionReason":o.RejectionReason,"createdAt":o.CreatedAt,"updatedAt":o.UpdatedAt}}
func shopBotAuth(next http.Handler)http.Handler{
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		expected:=os.Getenv("AMIN_TELEGRAM_SHOP_TOKEN");got:=r.Header.Get("X-AMIN-BOT-TOKEN")
		if len(expected)<32{writeJSON(w,http.StatusServiceUnavailable,response{"error":"Telegram shop API token is not configured"});return}
		if len(got)!=len(expected)||subtle.ConstantTimeCompare([]byte(got),[]byte(expected))!=1{writeJSON(w,http.StatusUnauthorized,response{"error":"invalid bot API token"});return}
		remote:=r.RemoteAddr;if host,_,err:=net.SplitHostPort(remote);err==nil{remote=host};ip:=net.ParseIP(remote)
		if r.TLS==nil&&(ip==nil||(!ip.IsLoopback()&&!ip.IsPrivate())){writeJSON(w,http.StatusForbidden,response{"error":"Telegram shop API requires HTTPS or a private connection"});return}
		next.ServeHTTP(w,r)
	})
}
func validShopCurrency(value string)bool{value=strings.ToUpper(strings.TrimSpace(value));if len(value)<3||len(value)>8{return false};for _,r:=range value{if r<65||r>90{return false}};return true}
func canonicalShopProtocol(p string)string{p=strings.ToLower(p);if p=="hysteria2"{return "hysteria"};return p}
func shopProtocolSupported(p string)bool{switch canonicalShopProtocol(p){case "vless","vmess","trojan","shadowsocks","anytls","tuic","hysteria","hysteria2":return true};return false}
func shopPublicURL()string{
	raw:=strings.TrimRight(strings.TrimSpace(os.Getenv("AMIN_PANEL_PUBLIC_URL")),"/")
	u,err:=url.Parse(raw);if err!=nil||!strings.EqualFold(u.Scheme,"https")||u.Host==""||u.User!=nil||(u.Path!=""&&u.Path!="/")||u.RawQuery!=""||u.Fragment!=""{return ""}
	return raw
}
func shopClientSettings(order store.ShopOrder,inbound map[string]any)(map[string]any,string,error){
	client:=map[string]any{"email":"tg-"+order.ID[:12],"enable":true,"totalGB":order.QuotaBytes,"expiryTime":time.Now().Add(time.Duration(order.DurationDays)*24*time.Hour).UnixMilli(),"limitIp":0}
	identity:=""
	switch canonicalShopProtocol(order.Protocol){
	case "vless","vmess","tuic":
		identity=randomUUIDString();client["id"]=identity
		if canonicalShopProtocol(order.Protocol)=="tuic"{client["password"]=randomHex(24)}
	case "trojan","anytls":
		identity=randomHex(24);client["password"]=identity
	case "shadowsocks":
		identity=stringValue(client["email"]);client["method"]=stringValue(objectValue(inbound["settings"])["method"]);if identity==""{return nil,"",errors.New("could not create shadowsocks identity")};if client["method"]==""{client["method"]="chacha20-ietf-poly1305"};client["password"]=randomHex(24)
	case "hysteria","hysteria2":
		identity=randomHex(24);client["auth"]=identity
	default:return nil,"",errors.New("unsupported shop protocol")
	}
	return map[string]any{"clients":[]any{client}},identity,nil
}
func randomUUIDString()string{
	b:=make([]byte,16);if _,err:=rand.Read(b);err!=nil{return newID()};b[6]=(b[6]&0x0f)|0x40;b[8]=(b[8]&0x3f)|0x80;h:=hex.EncodeToString(b);return h[:8]+"-"+h[8:12]+"-"+h[12:16]+"-"+h[16:20]+"-"+h[20:]
}
func approveShopOrder(w http.ResponseWriter,r *http.Request,db *store.Store){
	id:=r.PathValue("id");if shopPublicURL()==""{writeJSON(w,http.StatusPreconditionRequired,response{"error":"set AMIN_PANEL_PUBLIC_URL to an HTTPS URL before approving shop orders"});return}
	snapshot:=db.Snapshot();var order *store.ShopOrder;for _,o:=range snapshot.ShopOrders{if o.ID==id{copy:=o;order=&copy;break}}
	if order==nil{writeJSON(w,http.StatusNotFound,response{"error":"order not found"});return}
	if order.Status=="delivered"{writeJSON(w,http.StatusOK,map[string]any{"status":order.Status,"subscriptionUrl":shopPublicURL()+"/sub/"+order.SubscriptionToken,"subscriptionPageUrl":shopPublicURL()+"/subscription/"+order.SubscriptionToken});return}
	if order.ReceiptFileID==""||(order.Status!="awaiting_review"&&order.Status!="provisioning_failed"&&!(order.Status=="provisioning"&&time.Since(order.UpdatedAt)>5*time.Minute)){writeJSON(w,http.StatusConflict,response{"error":"order is not ready for approval or is already provisioning"});return}
	ec,err:=engine.FromEnv();if err!=nil{writeJSON(w,http.StatusServiceUnavailable,response{"error":"VPN engine is not configured"});return};rows,err:=ec.ListInbounds();if err!=nil{writeJSON(w,http.StatusBadGateway,response{"error":"could not list VPN inbounds"});return}
	var inbound map[string]any;for _,raw:=range rows{var v map[string]any;if json.Unmarshal(raw,&v)==nil&&int(numericValue(v["id"]))==order.InboundID{inbound=v;break}}
	if inbound==nil||strings.ToLower(stringValue(inbound["protocol"]))!=strings.ToLower(order.Protocol){writeJSON(w,http.StatusConflict,response{"error":"plan inbound no longer exists or protocol changed"});return};if enabled,ok:=inbound["enable"].(bool);ok&&!enabled{writeJSON(w,http.StatusConflict,response{"error":"plan inbound is disabled"});return}
	claimToken:=randomHex(16)
	settingsJSON:=[]byte(order.ClientSettings)
	if len(settingsJSON)==0{
		settings,identity,e:=shopClientSettings(*order,inbound);if e!=nil{writeJSON(w,http.StatusBadRequest,response{"error":e.Error()});return};settingsJSON,e=json.Marshal(settings);if e!=nil{writeJSON(w,http.StatusInternalServerError,response{"error":"could not encode client settings"});return}
		reserved:=false
		err=db.Update(func(st *store.State)error{for i:=range st.ShopOrders{o:=&st.ShopOrders[i];if o.ID!=id{continue};if (o.Status!="awaiting_review"&&o.Status!="provisioning_failed")||o.ClientSettings!=""{return errors.New("order is already reserved or its state changed")};o.ClientSettings=string(settingsJSON);o.ClientIdentity=identity;o.ProvisioningToken=claimToken;o.Status="provisioning";o.Error="";o.UpdatedAt=time.Now().UTC();*order=*o;reserved=true;return nil};return os.ErrNotExist})
		if err!=nil||!reserved{writeJSON(w,http.StatusConflict,response{"error":"could not reserve order for provisioning; another request may already own it"});return}
	}else{
		claimed:=false
		err=db.Update(func(st *store.State)error{for i:=range st.ShopOrders{o:=&st.ShopOrders[i];if o.ID!=id{continue};if o.Status!="provisioning_failed"&&!(o.Status=="provisioning"&&time.Since(o.UpdatedAt)>5*time.Minute){return errors.New("order is already being provisioned or its state changed")};o.Status="provisioning";o.ProvisioningToken=claimToken;o.Error="";o.UpdatedAt=time.Now().UTC();*order=*o;claimed=true;return nil};return os.ErrNotExist})
		if err!=nil||!claimed{writeJSON(w,http.StatusConflict,response{"error":"order is already being provisioned; retry after its state is reconciled"});return}
	}
	inLive,client,err:=findSubscriptionClient(ec,order.InboundID,order.ClientIdentity)
	if err!=nil{failShopOrder(db,id,claimToken,err);writeJSON(w,http.StatusBadGateway,response{"error":"could not check existing VPN client: "+err.Error()});return}
	if client==nil{
		if _,err=ec.AddClient(order.InboundID,settingsJSON);err!=nil{failShopOrder(db,id,claimToken,err);writeJSON(w,http.StatusBadGateway,response{"error":"VPN client provisioning failed: "+err.Error()});return}
		inLive,client,err=findSubscriptionClient(ec,order.InboundID,order.ClientIdentity)
		if err!=nil||client==nil{if err==nil{err=errors.New("VPN engine did not return the provisioned client")};failShopOrder(db,id,claimToken,err);writeJSON(w,http.StatusBadGateway,response{"error":err.Error()});return}
	}
	if !subscriptionClientActive(inLive,client,time.Now()){err=errors.New("provisioned VPN client is disabled or expired");failShopOrder(db,id,claimToken,err);writeJSON(w,http.StatusConflict,response{"error":err.Error()});return}
	content,ok:=renderLiveSubscription(inLive,client,shopPublicURLHost());if !ok{err=errors.New("this protocol cannot produce a secure subscription link");failShopOrder(db,id,claimToken,err);writeJSON(w,http.StatusConflict,response{"error":err.Error()});return}
	token:=order.SubscriptionToken;if token==""{token=randomHex(24)}
	sub:=store.Subscription{Token:token,Name:order.ClientName,Content:content,InboundID:order.InboundID,Identity:order.ClientIdentity,CreatedAt:time.Now().UTC()}
	err=db.Update(func(st *store.State)error{for i:=range st.ShopOrders{o:=&st.ShopOrders[i];if o.ID!=id{return nil};if o.Status!="provisioning"||o.ProvisioningToken!=claimToken{return errors.New("order provisioning claim was superseded")};if o.SubscriptionToken==""{o.SubscriptionToken=token;st.Subscriptions=append(st.Subscriptions,sub)};o.Status="delivered";o.ProvisioningToken="";o.Error="";o.UpdatedAt=time.Now().UTC();*order=*o;return nil};return os.ErrNotExist})
	if err!=nil{failShopOrder(db,id,claimToken,err);writeJSON(w,http.StatusInternalServerError,response{"error":"client was provisioned but order finalization failed: "+err.Error()});return}
	writeJSON(w,http.StatusOK,map[string]any{"status":"delivered","orderId":id,"subscriptionUrl":shopPublicURL()+"/sub/"+order.SubscriptionToken,"subscriptionPageUrl":shopPublicURL()+"/subscription/"+order.SubscriptionToken,"subscriptionToken":order.SubscriptionToken})
}
func shopPublicURLHost()string{u,_:=url.Parse(shopPublicURL());if u==nil{return ""};return u.Host}
func failShopOrder(db *store.Store,id,claimToken string,cause error){_ = db.Update(func(st *store.State)error{for i:=range st.ShopOrders{if st.ShopOrders[i].ID==id{if st.ShopOrders[i].Status!="provisioning"||st.ShopOrders[i].ProvisioningToken!=claimToken{return nil};st.ShopOrders[i].Status="provisioning_failed";st.ShopOrders[i].ProvisioningToken="";st.ShopOrders[i].Error=cause.Error();st.ShopOrders[i].UpdatedAt=time.Now().UTC();return nil}};return os.ErrNotExist})}
