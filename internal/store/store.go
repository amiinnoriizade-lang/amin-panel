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
type Node struct { ID string `json:"id"`; Name string `json:"name"`; Address string `json:"address"`; AgentAddress string `json:"agentAddress,omitempty"`; AgentPort int `json:"agentPort"`; AgentTLS bool `json:"agentTLS,omitempty"`; Status string `json:"status"`; AgentVersion string `json:"agentVersion,omitempty"`; LastSeen *time.Time `json:"lastSeen,omitempty"`; LastError string `json:"lastError,omitempty"`; CreatedAt time.Time `json:"createdAt"` }
type Inbound struct { ID string `json:"id"`; NodeID string `json:"nodeId"`; Name string `json:"name"`; Protocol string `json:"protocol"`; Port int `json:"port"`; Status string `json:"status"`; CreatedAt time.Time `json:"createdAt"` }
type Client struct { ID string `json:"id"`; InboundID string `json:"inboundId"`; Username string `json:"username"`; Enabled bool `json:"enabled"`; CreatedAt time.Time `json:"createdAt"` }
type State struct { Admin *Admin `json:"admin,omitempty"`; Nodes []Node `json:"nodes"`; Inbounds []Inbound `json:"inbounds"`; Clients []Client `json:"clients"` }

type Store struct { mu sync.RWMutex; path string; state State }

func Open(path string) (*Store,error) {
	s:=&Store{path:path,state:State{Nodes:[]Node{},Inbounds:[]Inbound{},Clients:[]Client{}}}
	b,err:=os.ReadFile(path)
	if err==nil { if err=json.Unmarshal(b,&s.state); err!=nil{return nil,err} }
	if err!=nil && !errors.Is(err,os.ErrNotExist){return nil,err}
	return s,nil
}
func (s *Store) Snapshot() State { s.mu.RLock(); defer s.mu.RUnlock(); return s.state }
func (s *Store) Update(fn func(*State) error) error {
	s.mu.Lock(); defer s.mu.Unlock()
	next:=s.state
	if err:=fn(&next);err!=nil{return err}
	b,err:=json.MarshalIndent(next,"","  ");if err!=nil{return err}
	if err=os.MkdirAll(filepath.Dir(s.path),0700);err!=nil{return err}
	tmp:=s.path+".tmp"
	if err=os.WriteFile(tmp,b,0600);err!=nil{return err}
	if err=os.Rename(tmp,s.path);err!=nil{return err}
	s.state=next
	return nil
}
