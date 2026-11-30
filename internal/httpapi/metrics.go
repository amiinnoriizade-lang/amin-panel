package httpapi

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type hostSnapshot struct {
	mu sync.Mutex
	last time.Time
	cpuTotal, cpuIdle uint64
	netRX, netTX uint64
}
var hostMetrics hostSnapshot

type geoSnapshot struct {
 City string `json:"city"`
 Country string `json:"country_name"`
 CountryCode string `json:"country_code"`
 IP string `json:"ip"`
 Provider string `json:"org"`
 Latitude float64 `json:"latitude"`
 Longitude float64 `json:"longitude"`
}
var geoCache struct {
 sync.Mutex
 until time.Time
 value geoSnapshot
}
var nodeGeoCache=struct{sync.Mutex; values map[string]geoSnapshot}{values:map[string]geoSnapshot{}}

func serverGeo() geoSnapshot {
 geoCache.Lock()
 defer geoCache.Unlock()
 if time.Now().Before(geoCache.until) { return geoCache.value }
 value:=geoSnapshot{}
 client:=http.Client{Timeout:2*time.Second}
 if response,err:=client.Get("https://ipapi.co/json/");err==nil {
  defer response.Body.Close()
  if response.StatusCode==http.StatusOK { _=json.NewDecoder(response.Body).Decode(&value) }
 }
 // Cache both successful and failed lookups briefly to avoid hammering the provider.
 ttl:=10*time.Minute
 if value.IP!="" || value.CountryCode!="" { ttl=6*time.Hour }
 geoCache.value=value
 geoCache.until=time.Now().Add(ttl)
 return value
}

func lookupNodeGeo(rawIP string) geoSnapshot {
 ip:=net.ParseIP(strings.TrimSpace(rawIP));if ip==nil||ip.IsPrivate()||ip.IsLoopback()||ip.IsLinkLocalUnicast()||ip.IsUnspecified(){return geoSnapshot{}}
 key:=ip.String()
 nodeGeoCache.Lock();cached,ok:=nodeGeoCache.values[key];nodeGeoCache.Unlock();if ok{return cached}
 value:=geoSnapshot{}
 client:=http.Client{Timeout:1800*time.Millisecond}
 if response,err:=client.Get("https://ipapi.co/"+key+"/json/");err==nil{
  defer response.Body.Close()
  if response.StatusCode==http.StatusOK{_ = json.NewDecoder(io.LimitReader(response.Body,1<<20)).Decode(&value)}
 }
 nodeGeoCache.Lock();nodeGeoCache.values[key]=value;nodeGeoCache.Unlock()
 return value
}

func readHostMetrics() map[string]any {
	now:=time.Now()
	out:=map[string]any{"cores":runtime.NumCPU(),"arch":runtime.GOARCH,"goVersion":runtime.Version()}
	if b,e:=os.ReadFile("/etc/os-release");e==nil {
		for _,line:=range strings.Split(string(b),"\n"){if strings.HasPrefix(line,"PRETTY_NAME="){out["os"]=strings.Trim(strings.TrimPrefix(line,"PRETTY_NAME="),"\"");break}}
	}
	if b,e:=os.ReadFile("/proc/sys/kernel/osrelease");e==nil{out["kernel"]=strings.TrimSpace(string(b))}
	if b,e:=os.ReadFile("/proc/uptime");e==nil{f:=strings.Fields(string(b));if len(f)>0{if n,e:=strconv.ParseFloat(f[0],64);e==nil{out["uptimeSeconds"]=int64(n)}}}
	var total,idle uint64
	if f,e:=os.Open("/proc/stat");e==nil{sc:=bufio.NewScanner(f);if sc.Scan(){v:=strings.Fields(sc.Text());for i,x:=range v{if i==0{continue};n,_:=strconv.ParseUint(x,10,64);total+=n;if i==4||i==5{idle+=n}}};_ = f.Close()}
	var memTotal,memAvail uint64
	if f,e:=os.Open("/proc/meminfo");e==nil{sc:=bufio.NewScanner(f);for sc.Scan(){v:=strings.Fields(sc.Text());if len(v)<2{continue};n,_:=strconv.ParseUint(v[1],10,64);switch v[0]{case "MemTotal:":memTotal=n;case "MemAvailable:":memAvail=n}};_ = f.Close()}
	if memTotal>0{used:=memTotal-memAvail;out["ram"] = map[string]any{"totalBytes":memTotal*1024,"usedBytes":used*1024,"percent":roundPercent(float64(used)/float64(memTotal)*100)}}
	var fs syscall.Statfs_t
	if e:=syscall.Statfs("/",&fs);e==nil{totalBytes:=fs.Blocks*uint64(fs.Bsize);freeBytes:=fs.Bavail*uint64(fs.Bsize);used:=totalBytes-freeBytes;if totalBytes>0{out["disk"]=map[string]any{"totalBytes":totalBytes,"usedBytes":used,"percent":roundPercent(float64(used)/float64(totalBytes)*100),"mount":"/"}}}
	var rx,tx uint64
	if f,e:=os.Open("/proc/net/dev");e==nil{sc:=bufio.NewScanner(f);for sc.Scan(){line:=strings.TrimSpace(sc.Text());if strings.Contains(line,":"){p:=strings.SplitN(line,":",2);name:=strings.TrimSpace(p[0]);if name=="lo"{continue};v:=strings.Fields(p[1]);if len(v)>8{a,_:=strconv.ParseUint(v[0],10,64);b,_:=strconv.ParseUint(v[8],10,64);rx+=a;tx+=b}}};_ = f.Close()}
	hostMetrics.mu.Lock()
	var cpu float64
	if total>hostMetrics.cpuTotal&&idle>=hostMetrics.cpuIdle{dt:=total-hostMetrics.cpuTotal;di:=idle-hostMetrics.cpuIdle;if dt>0{cpu=roundPercent(float64(dt-di)/float64(dt)*100)}}
	var rxRate,txRate float64
	if !hostMetrics.last.IsZero(){seconds:=now.Sub(hostMetrics.last).Seconds();if seconds>0&&rx>=hostMetrics.netRX&&tx>=hostMetrics.netTX{rxRate=float64(rx-hostMetrics.netRX)/seconds;txRate=float64(tx-hostMetrics.netTX)/seconds}}
	hostMetrics.last=now;hostMetrics.cpuTotal=total;hostMetrics.cpuIdle=idle;hostMetrics.netRX=rx;hostMetrics.netTX=tx
	hostMetrics.mu.Unlock()
	out["cpu"]=map[string]any{"percent":cpu}
	out["network"]=map[string]any{"rxBytesPerSecond":rxRate,"txBytesPerSecond":txRate,"rxTotalBytes":rx,"txTotalBytes":tx}
	geo:=serverGeo()
 city:=os.Getenv("AMIN_PANEL_LOCATION_CITY");if city==""{city=geo.City}
 country:=os.Getenv("AMIN_PANEL_LOCATION_COUNTRY");if country==""{country=geo.Country}
 code:=strings.ToUpper(os.Getenv("AMIN_PANEL_LOCATION_CODE"));if code==""{code=strings.ToUpper(geo.CountryCode)}
 publicIP:=os.Getenv("AMIN_PANEL_PUBLIC_IP");if publicIP==""{publicIP=geo.IP}
 provider:=os.Getenv("AMIN_PANEL_PROVIDER");if provider==""{provider=geo.Provider}
 out["location"]=map[string]any{"city":city,"country":country,"countryCode":code,"flag":countryFlag(code),"publicIP":publicIP,"provider":provider,"latitude":geo.Latitude,"longitude":geo.Longitude}
	out["sampledAt"]=now.UTC().Format(time.RFC3339)
	return out
}
func roundPercent(v float64)float64{if v<0{return 0};if v>100{return 100};return float64(int(v*10+0.5))/10}
func countryFlag(code string)string{code=strings.ToUpper(code);if len(code)!=2{return ""};a,b:=rune(code[0]),rune(code[1]);if a<'A'||a>'Z'||b<'A'||b>'Z'{return ""};return string([]rune{rune(0x1F1E6)+a-'A',rune(0x1F1E6)+b-'A'})}
