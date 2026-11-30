package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type envelope struct { Success bool `json:"success"`; Msg string `json:"msg,omitempty"`; Obj any `json:"obj,omitempty"` }
type config struct { Inbounds []map[string]any `json:"inbounds"`; Outbounds []any `json:"outbounds"`; Routing map[string]any `json:"routing,omitempty"`; Other map[string]json.RawMessage `json:"-"` }
var (
	token = os.Getenv("AMIN_NODE_TOKEN")
	listen = env("AMIN_NODE_LISTEN", "127.0.0.1:8787")
	configPath = env("AMIN_XRAY_CONFIG", "/usr/local/etc/xray/config.json")
	xrayBin = env("AMIN_XRAY_BINARY", "/usr/local/bin/xray")
	xrayService = env("AMIN_XRAY_SERVICE", "xray")
	mu sync.Mutex
)
func env(k, d string) string { if v:=strings.TrimSpace(os.Getenv(k)); v!="" { return v }; return d }
func write(w http.ResponseWriter, status int, ok bool, msg string, obj any) { w.Header().Set("Content-Type","application/json"); w.WriteHeader(status); _=json.NewEncoder(w).Encode(envelope{ok,msg,obj}) }
func readConfig() (map[string]any,error) { b,e:=os.ReadFile(configPath); if e!=nil{return nil,e}; var v map[string]any; e=json.Unmarshal(b,&v); if e!=nil{return nil,e}; if _,ok:=v["inbounds"]; !ok { v["inbounds"]=[]any{} }; return v,nil }
func inbounds(c map[string]any) []any { a,_:=c["inbounds"].([]any); return a }
func str(v any) string { s,_:=v.(string); return s }
func persist(c map[string]any) error {
	b,e:=json.MarshalIndent(c,"","  "); if e!=nil{return e}
	if e=os.MkdirAll(filepath.Dir(configPath),0750); e!=nil{return e}
	backup:=configPath+".amin-backup-"+time.Now().Format("20060102-150405")
	old,e:=os.ReadFile(configPath); if e!=nil{return e}
	if e=os.WriteFile(backup,old,0600); e!=nil{return e}
	tmp:=configPath+".amin-tmp"; if e=os.WriteFile(tmp,b,0600); e!=nil{return e}
	if e=os.Rename(tmp,configPath); e!=nil{return e}
	if out,e:=exec.Command(xrayBin,"run","-test","-config",configPath).CombinedOutput(); e!=nil { _=os.WriteFile(configPath,old,0600); return fmt.Errorf("Xray config validation failed: %s: %w",strings.TrimSpace(string(out)),e) }
	if out,e:=exec.Command("systemctl","restart",xrayService).CombinedOutput(); e!=nil { _=os.WriteFile(configPath,old,0600); _,_=exec.Command("systemctl","restart",xrayService).CombinedOutput(); return fmt.Errorf("Xray restart failed; previous config restored: %s: %w",strings.TrimSpace(string(out)),e) }
	return nil
}
func api(w http.ResponseWriter,r *http.Request) {
	if r.Method==http.MethodGet && r.URL.Path=="/health" { write(w,200,true,"",map[string]any{"status":"ok","version":"0.1.0"}); return }
	if len(token)<32 || !strings.HasPrefix(r.Header.Get("Authorization"),"Bearer ") || subtle.ConstantTimeCompare([]byte(strings.TrimPrefix(r.Header.Get("Authorization"),"Bearer ")),[]byte(token))!=1 { write(w,401,false,"unauthorized",nil); return }
	switch {
	case r.Method=="GET" && r.URL.Path=="/api/v1/capabilities":
		write(w,200,true,"",map[string]any{"version":"0.1.0","capabilities":[]string{"health","system","capabilities","inbounds.list","inbounds.create","inbounds.delete","clients.create","clients.delete"},"protocols":[]string{"vless","vmess","trojan","shadowsocks"},"xrayManagement":true})
	case r.Method=="GET" && r.URL.Path=="/api/v1/system":
		h,_:=os.Hostname(); u,_:=exec.Command("uptime","-p").Output(); write(w,200,true,"",map[string]any{"hostname":h,"uptime":strings.TrimSpace(string(u))})
	case r.Method=="GET" && r.URL.Path=="/api/v1/inbounds":
		mu.Lock(); defer mu.Unlock(); c,e:=readConfig(); if e!=nil {write(w,500,false,e.Error(),nil);return}; write(w,200,true,"",map[string]any{"inbounds":inbounds(c)})
	case r.Method=="POST" && r.URL.Path=="/api/v1/inbounds":
		var item map[string]any; if e:=decode(r,&item);e!=nil {write(w,400,false,e.Error(),nil);return}; tag:=str(item["tag"]); if tag=="" {write(w,400,false,"inbound tag is required",nil);return}
		mu.Lock(); defer mu.Unlock(); c,e:=readConfig(); if e!=nil {write(w,500,false,e.Error(),nil);return}; for _,v:=range inbounds(c) {if m,ok:=v.(map[string]any);ok && str(m["tag"])==tag {write(w,409,false,"inbound tag already exists",nil);return}}
		c["inbounds"]=append(inbounds(c),item); if e=persist(c);e!=nil {write(w,400,false,e.Error(),nil);return}; write(w,200,true,"",map[string]any{"tag":tag})
	case strings.HasPrefix(r.URL.Path,"/api/v1/inbounds/") && strings.HasSuffix(r.URL.Path,"/clients") && r.Method=="POST":
		parts:=strings.Split(strings.Trim(r.URL.Path,"/"),"/"); if len(parts)!=5 {write(w,404,false,"not found",nil);return}; var cl map[string]any; if e:=decode(r,&cl);e!=nil {write(w,400,false,e.Error(),nil);return}
		mu.Lock(); defer mu.Unlock(); c,e:=readConfig(); if e!=nil {write(w,500,false,e.Error(),nil);return}; found:=false
		for _,v:=range inbounds(c) {m,ok:=v.(map[string]any);if !ok||str(m["tag"])!=parts[3]{continue}; s,_:=m["settings"].(map[string]any); if s==nil{s=map[string]any{};m["settings"]=s}; a,_:=s["clients"].([]any); if a==nil{a=[]any{}}; a=append(a,cl);s["clients"]=a;found=true}
		if !found {write(w,404,false,"inbound not found",nil);return}; if e=persist(c);e!=nil {write(w,400,false,e.Error(),nil);return}; write(w,200,true,"",map[string]any{"ok":true})
	case strings.HasPrefix(r.URL.Path,"/api/v1/inbounds/") && strings.HasSuffix(r.URL.Path,"/clients") && r.Method=="DELETE":
		parts:=strings.Split(strings.Trim(r.URL.Path,"/"),"/"); if len(parts)!=5 {write(w,404,false,"not found",nil);return}; email:=r.URL.Query().Get("email"); if email=="" {write(w,400,false,"email is required",nil);return}
		mu.Lock(); defer mu.Unlock(); c,e:=readConfig(); if e!=nil {write(w,500,false,e.Error(),nil);return}; found:=false
		for _,v:=range inbounds(c) {m,ok:=v.(map[string]any);if !ok||str(m["tag"])!=parts[3]{continue}; s,_:=m["settings"].(map[string]any); a,_:=s["clients"].([]any); next:=[]any{};for _,x:=range a {cl,_:=x.(map[string]any);if str(cl["email"])==email {found=true;continue};next=append(next,x)};s["clients"]=next}
		if !found {write(w,404,false,"client not found",nil);return};if e=persist(c);e!=nil {write(w,400,false,e.Error(),nil);return};write(w,200,true,"",map[string]any{"ok":true})
	case strings.HasPrefix(r.URL.Path,"/api/v1/inbounds/") && r.Method=="DELETE":
		tag:=strings.TrimPrefix(r.URL.Path,"/api/v1/inbounds/"); if tag==""||strings.Contains(tag,"/") {write(w,400,false,"invalid tag",nil);return};mu.Lock();defer mu.Unlock();c,e:=readConfig();if e!=nil{write(w,500,false,e.Error(),nil);return};next:=[]any{};found:=false;for _,v:=range inbounds(c){m,_:=v.(map[string]any);if str(m["tag"])==tag{found=true;continue};next=append(next,v)};if !found{write(w,404,false,"inbound not found",nil);return};c["inbounds"]=next;if e=persist(c);e!=nil{write(w,400,false,e.Error(),nil);return};write(w,200,true,"",map[string]any{"ok":true})
	default: write(w,404,false,"not found",nil)
	}
}
func decode(r *http.Request,v any) error {defer r.Body.Close();d:=json.NewDecoder(io.LimitReader(r.Body,1<<20));d.DisallowUnknownFields();return d.Decode(v)}
func main(){ if len(token)<32 {fmt.Fprintln(os.Stderr,"AMIN_NODE_TOKEN must contain at least 32 characters");os.Exit(1)}; host,_,e:=net.SplitHostPort(listen);if e!=nil {fmt.Fprintln(os.Stderr,e);os.Exit(1)}; ip:=net.ParseIP(host);if ip==nil {fmt.Fprintln(os.Stderr,"Agent listener must use an IP address");os.Exit(1)};if !ip.IsLoopback() && strings.ToLower(os.Getenv("AMIN_NODE_ALLOW_PUBLIC"))!="yes" {fmt.Fprintln(os.Stderr,"non-loopback Agent bind requires AMIN_NODE_ALLOW_PUBLIC=yes and a trusted private network/firewall");os.Exit(1)}; mux:=http.NewServeMux();mux.HandleFunc("/",api);s:=&http.Server{Addr:listen,Handler:mux,ReadHeaderTimeout:5*time.Second,ReadTimeout:15*time.Second,WriteTimeout:30*time.Second,IdleTimeout:60*time.Second};fmt.Printf("AMIN node agent listening on %s\n",listen);if e:=s.ListenAndServe();e!=nil&&!errors.Is(e,http.ErrServerClosed){fmt.Fprintln(os.Stderr,e);os.Exit(1)} }
