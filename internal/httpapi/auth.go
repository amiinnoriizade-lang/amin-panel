package httpapi

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/amiinnoriizade-lang/amin-panel/internal/store"
)

type session struct { username string; expires time.Time }
type loginWindow struct { failures int; resetAt time.Time }
type authManager struct { db *store.Store; mu sync.Mutex; sessions map[string]session; loginAttempts map[string]loginWindow }

func newAuth(db *store.Store)*authManager{return &authManager{db:db,sessions:map[string]session{},loginAttempts:map[string]loginWindow{}}}
const maxLoginFailures = 8
const loginWindowDuration = 5*time.Minute

func (a *authManager) loginAllowed(ip string, now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	window,ok:=a.loginAttempts[ip]
	if !ok||!now.Before(window.resetAt) { delete(a.loginAttempts,ip); return true }
	return window.failures<maxLoginFailures
}
func (a *authManager) recordLoginFailure(ip string, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.loginAttempts)>4096 {
		for key,value:=range a.loginAttempts { if !now.Before(value.resetAt) { delete(a.loginAttempts,key) } }
	}
	window,ok:=a.loginAttempts[ip]
	if !ok||!now.Before(window.resetAt) { window=loginWindow{resetAt:now.Add(loginWindowDuration)} }
	window.failures++
	a.loginAttempts[ip]=window
}
func (a *authManager) clearLoginFailures(ip string) {
	a.mu.Lock();delete(a.loginAttempts,ip);a.mu.Unlock()
}
func remoteIP(r *http.Request) string {
	host,_,err:=net.SplitHostPort(r.RemoteAddr)
	if err==nil&&host!="" { return host }
	if net.ParseIP(r.RemoteAddr)!=nil { return r.RemoteAddr }
	return "unknown"
}
func randomHex(n int)string{b:=make([]byte,n);if _,e:=rand.Read(b);e!=nil{panic(e)};return hex.EncodeToString(b)}
func pbkdf2(password,salt []byte,iterations int)[]byte{
	mac:=hmac.New(sha256.New,password);mac.Write(append(append([]byte{},salt...),0,0,0,1));u:=mac.Sum(nil);out:=append([]byte{},u...)
	for i:=1;i<iterations;i++{mac=hmac.New(sha256.New,password);mac.Write(u);u=mac.Sum(nil);for j:=range out{out[j]^=u[j]}}
	return out
}
func (a *authManager) setup(w http.ResponseWriter,r *http.Request){
	if r.Method!=http.MethodPost{writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"});return}
	if a.db.Snapshot().Admin!=nil{writeJSON(w,http.StatusConflict,response{"error":"initial setup already completed"});return}
	var in struct{Username string `json:"username"`;Password string `json:"password"`}
	if json.NewDecoder(r.Body).Decode(&in)!=nil||len(in.Username)<3||len(in.Username)>64||len(in.Password)<12||len(in.Password)>256{writeJSON(w,http.StatusBadRequest,response{"error":"username must be 3-64 characters and password 12-256 characters"});return}
	salt:=randomHex(16);hash:=hex.EncodeToString(pbkdf2([]byte(in.Password),[]byte(salt),210000))
	if err:=a.db.Update(func(s *store.State)error{if s.Admin!=nil{return errSetupDone};s.Admin=&store.Admin{Username:in.Username,Salt:salt,PasswordHash:hash};return nil});err!=nil{writeJSON(w,http.StatusConflict,response{"error":"setup already completed"});return}
	a.issue(w,r,in.Username);writeJSON(w,http.StatusCreated,response{"ok":true,"username":in.Username})
}
var errSetupDone = &setupError{}
type setupError struct{}
func (*setupError)Error()string{return "setup complete"}

func (a *authManager) login(w http.ResponseWriter,r *http.Request){
	if r.Method!=http.MethodPost{writeJSON(w,http.StatusMethodNotAllowed,response{"error":"method not allowed"});return}
	ip:=remoteIP(r)
	now:=time.Now()
	if !a.loginAllowed(ip,now){w.Header().Set("Retry-After",strconv.Itoa(int(loginWindowDuration.Seconds())));writeJSON(w,http.StatusTooManyRequests,response{"error":"too many failed login attempts; try again in five minutes"});return}
	var in struct{Username string `json:"username"`;Password string `json:"password"`}
	if json.NewDecoder(r.Body).Decode(&in)!=nil{writeJSON(w,http.StatusBadRequest,response{"error":"invalid request"});return}
	admin:=a.db.Snapshot().Admin
	if admin==nil{writeJSON(w,http.StatusPreconditionRequired,response{"error":"initial setup required"});return}
	got:=pbkdf2([]byte(in.Password),[]byte(admin.Salt),210000)
	want,_:=hex.DecodeString(admin.PasswordHash)
	if in.Username!=admin.Username||subtle.ConstantTimeCompare(got,want)!=1{a.recordLoginFailure(ip,now);writeJSON(w,http.StatusUnauthorized,response{"error":"invalid credentials"});return}
	a.clearLoginFailures(ip)
	a.issue(w,r,in.Username);writeJSON(w,http.StatusOK,response{"ok":true,"username":in.Username})
}
func (a *authManager) issue(w http.ResponseWriter,r *http.Request,username string){
	token:=randomHex(32);a.mu.Lock();a.sessions[token]=session{username:username,expires:time.Now().Add(12*time.Hour)};a.mu.Unlock()
	secure:=r.TLS!=nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")),"https")
	http.SetCookie(w,&http.Cookie{Name:"amin_session",Value:token,Path:"/",HttpOnly:true,Secure:secure,SameSite:http.SameSiteStrictMode,MaxAge:43200})
}
func (a *authManager) logout(w http.ResponseWriter,r *http.Request){
	if c,e:=r.Cookie("amin_session");e==nil{a.mu.Lock();delete(a.sessions,c.Value);a.mu.Unlock()}
	http.SetCookie(w,&http.Cookie{Name:"amin_session",Value:"",Path:"/",HttpOnly:true,Secure:true,SameSite:http.SameSiteStrictMode,MaxAge:-1})
	writeJSON(w,http.StatusOK,response{"ok":true})
}
func (a *authManager) require(next http.Handler)http.Handler{
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		c,e:=r.Cookie("amin_session");if e!=nil{writeJSON(w,http.StatusUnauthorized,response{"error":"authentication required"});return}
		a.mu.Lock();s,ok:=a.sessions[c.Value];if ok&&time.Now().After(s.expires){delete(a.sessions,c.Value);ok=false};a.mu.Unlock()
		if !ok||len(c.Value)!=64||strings.TrimSpace(s.username)==""{writeJSON(w,http.StatusUnauthorized,response{"error":"session expired"});return}
		if r.Method!=http.MethodGet&&r.Method!=http.MethodHead&&r.Header.Get("X-AMIN-REQUEST")!="1"{writeJSON(w,http.StatusForbidden,response{"error":"request token required"});return}
		next.ServeHTTP(w,r)
	})
}
func (a *authManager) status(w http.ResponseWriter,r *http.Request){
	admin:=a.db.Snapshot().Admin
	if admin==nil{writeJSON(w,http.StatusOK,response{"setupRequired":true,"authenticated":false});return}
	c,e:=r.Cookie("amin_session");if e!=nil{writeJSON(w,http.StatusOK,response{"setupRequired":false,"authenticated":false});return}
	a.mu.Lock();s,ok:=a.sessions[c.Value];a.mu.Unlock()
	writeJSON(w,http.StatusOK,response{"setupRequired":false,"authenticated":ok&&time.Now().Before(s.expires),"username":s.username})
}

var _ = base64.StdEncoding
