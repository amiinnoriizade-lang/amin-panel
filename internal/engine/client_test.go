package engine

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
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
func TestAddInboundValidatesProtocolAndJSON(t *testing.T){
	c:=&Client{}
	_,err:=c.AddInbound(InboundInput{Name:"vpn",Protocol:"unknown",Port:443})
	if err==nil||!strings.Contains(err.Error(),"unsupported"){t.Fatalf("expected protocol validation, got %v",err)}
	_,err=c.AddInbound(InboundInput{Name:"vpn",Protocol:"pptp",Port:443,Settings:json.RawMessage("{")})
	if err==nil{t.Fatal("expected invalid JSON error")}
	_ = url.Values{}
}
