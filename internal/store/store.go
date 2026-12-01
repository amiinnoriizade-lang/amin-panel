package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Admin struct { Username string `json:"username"`; Salt string `json:"salt"`; PasswordHash string `json:"passwordHash"` }
type Node struct { ID string `json:"id"`; Name string `json:"name"`; Address string `json:"address"`; AgentAddress string `json:"agentAddress,omitempty"`; AgentPort int `json:"agentPort"`; AgentTLS bool `json:"agentTLS,omitempty"`; AgentTokenEncrypted string `json:"agentTokenEncrypted,omitempty"`; Status string `json:"status"`; AgentVersion string `json:"agentVersion,omitempty"`; LastSeen *time.Time `json:"lastSeen,omitempty"`; LastError string `json:"lastError,omitempty"`; CreatedAt time.Time `json:"createdAt"` }
type Inbound struct { ID string `json:"id"`; NodeID string `json:"nodeId"`; Name string `json:"name"`; Protocol string `json:"protocol"`; Port int `json:"port"`; Status string `json:"status"`; CreatedAt time.Time `json:"createdAt"` }
type Client struct { ID string `json:"id"`; InboundID string `json:"inboundId"`; Username string `json:"username"`; Enabled bool `json:"enabled"`; CreatedAt time.Time `json:"createdAt"` }
type Subscription struct { Token string `json:"token"`; Name string `json:"name"`; Content string `json:"content"`; InboundID int `json:"inboundId,omitempty"`; Identity string `json:"identity,omitempty"`; ResellerID string `json:"resellerId,omitempty"`; CreatedAt time.Time `json:"createdAt"` }
type Reseller struct {
	ID string `json:"id"`
	Username string `json:"username"`
	Salt string `json:"salt"`
	PasswordHash string `json:"passwordHash"`
	Nickname string `json:"nickname,omitempty"`
	Enable bool `json:"enable"`
	Unlimited bool `json:"unlimited"`
	AllowanceBytes int64 `json:"allowanceBytes"`
	SpentBytes int64 `json:"spentBytes"`
	DaysPerGB int64 `json:"daysPerGb"`
	MinCreateGB int64 `json:"minCreateGb"`
	MinAddGB int64 `json:"minAddGb"`
	AllowExternalProxy bool `json:"allowExternalProxy"`
	InboundIDs []int `json:"inboundIds"`
	CreatedAt time.Time `json:"createdAt"`
}
type ShopPlan struct {
	ID string `json:"id"`
	Name string `json:"name"`
	Description string `json:"description,omitempty"`
	InboundID int `json:"inboundId"`
	Protocol string `json:"protocol"`
	QuotaBytes int64 `json:"quotaBytes"`
	DurationDays int64 `json:"durationDays"`
	PriceMinor int64 `json:"priceMinor"`
	Currency string `json:"currency"`
	Enabled bool `json:"enabled"`
	CreatedAt time.Time `json:"createdAt"`
}
type ShopOrder struct {
	ID string `json:"id"`
	TelegramUserID int64 `json:"telegramUserId"`
	TelegramUsername string `json:"telegramUsername,omitempty"`
	ClientName string `json:"clientName"`
	PlanID string `json:"planId"`
	PlanName string `json:"planName"`
	Protocol string `json:"protocol"`
	InboundID int `json:"inboundId"`
	QuotaBytes int64 `json:"quotaBytes"`
	DurationDays int64 `json:"durationDays"`
	PriceMinor int64 `json:"priceMinor"`
	Currency string `json:"currency"`
	Status string `json:"status"`
	ReceiptFileID string `json:"receiptFileId,omitempty"`
	ReceiptCaption string `json:"receiptCaption,omitempty"`
	ClientIdentity string `json:"clientIdentity,omitempty"`
	ClientSettings string `json:"clientSettings,omitempty"`
	SubscriptionToken string `json:"subscriptionToken,omitempty"`
	ProvisioningToken string `json:"provisioningToken,omitempty"`
	Error string `json:"error,omitempty"`
	RejectionReason string `json:"rejectionReason,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
type ResellerClient struct {
	ResellerID string `json:"resellerId"`
	InboundID int `json:"inboundId"`
	Identity string `json:"identity"`
	Email string `json:"email"`
	ChargedBytes int64 `json:"chargedBytes"`
	ConsumedBytes int64 `json:"consumedBytes"`
	CreatedAt time.Time `json:"createdAt"`
}
type State struct { Admin *Admin `json:"admin,omitempty"`; Nodes []Node `json:"nodes"`; Inbounds []Inbound `json:"inbounds"`; Clients []Client `json:"clients"`; Subscriptions []Subscription `json:"subscriptions,omitempty"`; Resellers []Reseller `json:"resellers,omitempty"`; ResellerClients []ResellerClient `json:"resellerClients,omitempty"`; ShopPlans []ShopPlan `json:"shopPlans,omitempty"`; ShopOrders []ShopOrder `json:"shopOrders,omitempty"` }

type Store struct { mu sync.RWMutex; path string; state State }

func Open(path string) (*Store,error) {
	if path == "" { return nil, errors.New("store path is required") }
	s:=&Store{path:path,state:State{Nodes:[]Node{},Inbounds:[]Inbound{},Clients:[]Client{}}}
	b,err:=os.ReadFile(path)
	if err==nil {
		if err=json.Unmarshal(b,&s.state); err!=nil{return nil,err}
		s.state=cloneState(s.state)
	}
	if err!=nil && !errors.Is(err,os.ErrNotExist){return nil,err}
	if s.state.Nodes==nil{s.state.Nodes=[]Node{}}
	if s.state.Inbounds==nil{s.state.Inbounds=[]Inbound{}}
	if s.state.Clients==nil{s.state.Clients=[]Client{}}
	if s.state.Subscriptions==nil{s.state.Subscriptions=[]Subscription{}}
	if s.state.Resellers==nil{s.state.Resellers=[]Reseller{}}
	if s.state.ResellerClients==nil{s.state.ResellerClients=[]ResellerClient{}}
	if s.state.ShopPlans==nil{s.state.ShopPlans=[]ShopPlan{}}
	if s.state.ShopOrders==nil{s.state.ShopOrders=[]ShopOrder{}}
	return s,nil
}

// Snapshot returns a detached copy; callers cannot mutate the live store without Update.
func (s *Store) Snapshot() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneState(s.state)
}

func (s *Store) Update(fn func(*State) error) error {
	if fn == nil { return errors.New("store update callback is required") }
	s.mu.Lock()
	defer s.mu.Unlock()
	next:=cloneState(s.state)
	if err:=fn(&next);err!=nil{return err}
	b,err:=json.MarshalIndent(next,"","  ");if err!=nil{return err}
	dir:=filepath.Dir(s.path)
	if err=os.MkdirAll(dir,0700);err!=nil{return err}
	tmp,err:=os.CreateTemp(dir,".amin-panel-state-*.tmp")
	if err!=nil{return err}
	tmpName:=tmp.Name()
	defer os.Remove(tmpName)
	if err=tmp.Chmod(0600);err!=nil{_ = tmp.Close();return err}
	if _,err=tmp.Write(b);err!=nil{_ = tmp.Close();return err}
	if err=tmp.Sync();err!=nil{_ = tmp.Close();return err}
	if err=tmp.Close();err!=nil{return err}
	if err=os.Rename(tmpName,s.path);err!=nil{return err}
	if d,e:=os.Open(dir);e==nil{_ = d.Sync();_ = d.Close()}
	s.state=next
	return nil
}

func cloneState(in State) State {
	out:=in
	if in.Admin!=nil{a:=*in.Admin;out.Admin=&a}
	out.Nodes=append([]Node(nil),in.Nodes...)
	for i:=range out.Nodes{if in.Nodes[i].LastSeen!=nil{v:=*in.Nodes[i].LastSeen;out.Nodes[i].LastSeen=&v}}
	out.Inbounds=append([]Inbound(nil),in.Inbounds...)
	out.Clients=append([]Client(nil),in.Clients...)
	out.Subscriptions=append([]Subscription(nil),in.Subscriptions...)
	out.Resellers=append([]Reseller(nil),in.Resellers...)
	for i:=range out.Resellers{out.Resellers[i].InboundIDs=append([]int(nil),in.Resellers[i].InboundIDs...)}
	out.ResellerClients=append([]ResellerClient(nil),in.ResellerClients...)
	out.ShopPlans=append([]ShopPlan(nil),in.ShopPlans...)
	out.ShopOrders=append([]ShopOrder(nil),in.ShopOrders...)
	if out.Nodes==nil{out.Nodes=[]Node{}}
	if out.Inbounds==nil{out.Inbounds=[]Inbound{}}
	if out.Clients==nil{out.Clients=[]Client{}}
	if out.Subscriptions==nil{out.Subscriptions=[]Subscription{}}
	if out.Resellers==nil{out.Resellers=[]Reseller{}}
	if out.ResellerClients==nil{out.ResellerClients=[]ResellerClient{}}
	if out.ShopPlans==nil{out.ShopPlans=[]ShopPlan{}}
	if out.ShopOrders==nil{out.ShopOrders=[]ShopOrder{}}
	return out
}
