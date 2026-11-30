package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestSetupLoginAndProtectedAPI(t *testing.T) {
	t.Setenv("AMIN_PANEL_DATA",filepath.Join(t.TempDir(),"state.json"))
	h:=New()
	status:=httptest.NewRecorder()
	h.ServeHTTP(status,httptest.NewRequest(http.MethodGet,"/api/v1/auth/status",nil))
	var state map[string]any
	if err:=json.Unmarshal(status.Body.Bytes(),&state);err!=nil{t.Fatal(err)}
	if state["setupRequired"]!=true{t.Fatalf("expected setup required: %#v",state)}

	body:=bytes.NewBufferString(`{"username":"admin","password":"correct-horse-battery"}`)
	setup:=httptest.NewRecorder()
	h.ServeHTTP(setup,httptest.NewRequest(http.MethodPost,"/api/v1/auth/setup",body))
	if setup.Code!=http.StatusCreated{t.Fatalf("setup status %d: %s",setup.Code,setup.Body.String())}
	cookies:=setup.Result().Cookies()
	if len(cookies)==0{t.Fatal("setup did not issue session cookie")}

	req:=httptest.NewRequest(http.MethodGet,"/api/v1/nodes",nil)
	req.AddCookie(cookies[0])
	protected:=httptest.NewRecorder()
	h.ServeHTTP(protected,req)
	if protected.Code!=http.StatusOK{t.Fatalf("authenticated list status %d",protected.Code)}

	again:=httptest.NewRecorder()
	h.ServeHTTP(again,httptest.NewRequest(http.MethodPost,"/api/v1/auth/setup",bytes.NewBufferString(`{"username":"other","password":"another-strong-password"}`)))
	if again.Code!=http.StatusConflict{t.Fatalf("second setup should be rejected, got %d",again.Code)}
}

func TestProtectedMutationRequiresRequestHeader(t *testing.T){
	t.Setenv("AMIN_PANEL_DATA",filepath.Join(t.TempDir(),"state.json"))
	h:=New()
	setup:=httptest.NewRecorder()
	h.ServeHTTP(setup,httptest.NewRequest(http.MethodPost,"/api/v1/auth/setup",bytes.NewBufferString(`{"username":"admin","password":"correct-horse-battery"}`)))
	req:=httptest.NewRequest(http.MethodPost,"/api/v1/nodes",bytes.NewBufferString(`{"name":"edge","address":"192.0.2.2","agentPort":8787}`))
	req.AddCookie(setup.Result().Cookies()[0])
	w:=httptest.NewRecorder();h.ServeHTTP(w,req)
	if w.Code!=http.StatusForbidden{t.Fatalf("expected request header enforcement, got %d",w.Code)}
}


func TestLoginFailureThrottle(t *testing.T) {
	a:=&authManager{loginAttempts:map[string]loginWindow{}}
	now:=time.Now()
	for i:=0;i<maxLoginFailures;i++ {
		if !a.loginAllowed("192.0.2.10",now){t.Fatalf("attempt %d was blocked too early",i+1)}
		a.recordLoginFailure("192.0.2.10",now)
	}
	if a.loginAllowed("192.0.2.10",now){t.Fatal("source was not throttled after max failed attempts")}
	if !a.loginAllowed("192.0.2.11",now){t.Fatal("throttle leaked to another source")}
	if !a.loginAllowed("192.0.2.10",now.Add(loginWindowDuration)){t.Fatal("source remained blocked after the throttle window")}
	a.clearLoginFailures("192.0.2.10")
	if !a.loginAllowed("192.0.2.10",now){t.Fatal("successful-login reset did not clear throttle")}
}

func TestRemoteIPIgnoresForwardedHeaders(t *testing.T) {
	r:=httptest.NewRequest("POST","/login",nil)
	r.RemoteAddr="203.0.113.8:4567"
	r.Header.Set("X-Forwarded-For","198.51.100.4")
	if got:=remoteIP(r);got!="203.0.113.8"{t.Fatalf("remoteIP=%q, want socket peer",got)}
}
