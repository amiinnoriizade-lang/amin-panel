const $=id=>document.getElementById(id);
const protocolList=[["pptp","PPTP"],["l2tp-raw","L2TP RAW"],["l2tp","L2TP / IPsec"],["openvpn","OpenVPN"],["openconnect","OpenConnect"],["sstp","SSTP"],["ikev2","IKEv2 / IPsec"],["wg-c","WireGuard (kernel)"],["amneziawg","AmneziaWG"],["gre","GRE"],["mtproto","MTProto Proxy"],["ssh","SSH Tunnel"],["wireguard","WireGuard (Xray)"],["vless","VLESS"],["vmess","VMess"],["trojan","Trojan"],["shadowsocks","Shadowsocks"],["anytls","AnyTLS"],["tuic","TUIC"],["naive","Naive"],["hysteria","Hysteria"],["hysteria2","Hysteria 2"]];
let page="overview",role="admin",nodes=[],inbounds=[],clients=[],subscriptions=[],engineError="",clientError="",resellerInfo=null,resellerClients=[],resellerSubscriptions=[],resellerList=[],shopPlans=[],shopOrders=[];
let activeNode=null,nodeCapabilities=null,nodeSystem=null,remoteInbounds=[];
let trafficSamples=new Map(),liveSpeeds=new Map(),pollTimer=null,pollBusy=false,systemMetrics=null,worldMapUpdated=0;
const networkHistory={rx:[],tx:[]};
async function api(url,opts={}){const headers={"Content-Type":"application/json",...(opts.headers||{})};if(opts.method&&opts.method!=="GET")headers["X-AMIN-REQUEST"]="1";const r=await fetch(url,{...opts,headers,credentials:"same-origin"});let d={};try{d=await r.json()}catch{}if(!r.ok)throw Error(d.error||"درخواست انجام نشد");return d}
function showAuth(setup){$("auth").classList.remove("hidden");$("app").classList.add("hidden");$("auth-caption").textContent=setup?"ساخت حساب مدیر اصلی (حداقل ۱۲ نویسه برای رمز عبور)":"ورود به مرکز مدیریت شبکه";$("auth-submit").textContent=setup?"ساخت مدیر و ورود":"ورود امن";$("password").autocomplete=setup?"new-password":"current-password"}
async function boot(){try{try{const health=await api("/api/v1/health");if($("version-label"))$("version-label").textContent="نسخه "+(health.version||"—")}catch{}const s=await api("/api/v1/auth/status");if(!s.authenticated){showAuth(s.setupRequired);$("auth-form").dataset.setup=s.setupRequired?"1":"0";return}role=s.role||"admin";document.querySelectorAll(".nav").forEach(b=>b.classList.toggle("hidden",role==="reseller"?b.dataset.page!=="reseller":b.dataset.page==="reseller"));$("auth").classList.add("hidden");$("app").classList.remove("hidden");$("admin-name").textContent=s.username||"مدیر";if(role==="reseller"){page="reseller";await loadResellerView();render();return}page="overview";await loadAll();render();startLiveRefresh()}catch(e){showAuth(false);$("auth-error").textContent=e.message}}
$("auth-form").addEventListener("submit",async e=>{e.preventDefault();$("auth-error").textContent="";const body={username:$("username").value,password:$("password").value};try{await api($("auth-form").dataset.setup==="1"?"/api/v1/auth/setup":"/api/v1/auth/login",{method:"POST",body:JSON.stringify(body)});await boot()}catch(err){$("auth-error").textContent=err.message}});
$("logout").addEventListener("click",async()=>{try{await api("/api/v1/auth/logout",{method:"POST",body:"{}"})}finally{showAuth(false)}});
function updateTrafficSamples(rows){
 const now=Date.now(),nextSamples=new Map(),nextSpeeds=new Map();
 for(const x of rows){
  const key=String(x.inboundId)+":"+String(x.identity),up=Number(x.up)||0,down=Number(x.down)||0,prev=trafficSamples.get(key);
  if(prev&&now>prev.at){
   const seconds=(now-prev.at)/1000;
   nextSpeeds.set(key,{up:Math.max(0,(up-prev.up)/seconds),down:Math.max(0,(down-prev.down)/seconds)});
  }
  nextSamples.set(key,{up,down,at:now});
 }
 trafficSamples=nextSamples;liveSpeeds=nextSpeeds;
}
function formatRate(value){
 if(!Number.isFinite(value)||value<0)return "—";
 const units=["B/s","KB/s","MB/s","GB/s"];let n=value,i=0;
 while(n>=1024&&i<units.length-1){n/=1024;i++}
 return n.toFixed(i===0?0:1)+" "+units[i];
}
function fmtBytes(n){if(!Number.isFinite(Number(n)))return "—";let v=Number(n),u=["B","KB","MB","GB","TB"];let i=0;while(v>=1024&&i<u.length-1){v/=1024;i++}return (i===0?v.toFixed(0):v.toFixed(1))+" "+u[i]}
function renderNetworkChart(rx,tx){
 const svg=document.querySelector(".traffic-placeholder svg");
 if(!svg)return;
 const valid=Number.isFinite(rx)&&Number.isFinite(tx)&&rx>=0&&tx>=0;
 const note=document.querySelector(".traffic-lines b");
 if(!valid){if(note)note.textContent="داده ترافیک شبکه در دسترس نیست";svg.querySelectorAll(".chart-line,.chart-area").forEach(p=>p.setAttribute("d",""));return}
 networkHistory.rx.push(rx);networkHistory.tx.push(tx);
 if(networkHistory.rx.length>36){networkHistory.rx.shift();networkHistory.tx.shift()}
 const max=Math.max(1024,...networkHistory.rx,...networkHistory.tx);
 const coords=values=>values.map((v,i)=>({x:networkHistory.rx.length<2?300:i*600/(networkHistory.rx.length-1),y:150-(v/max)*125}));
 const path=points=>points.map((p,i)=>(i?"L":"M")+p.x.toFixed(1)+" "+p.y.toFixed(1)).join(" ");
 const rxPoints=coords(networkHistory.rx),txPoints=coords(networkHistory.tx);
 const rxLine=svg.querySelector(".chart-line"),rxArea=svg.querySelector(".chart-area"),txLine=svg.querySelector(".chart-line-upload"),txArea=svg.querySelector(".chart-area-upload");
 if(rxLine)rxLine.setAttribute("d",path(rxPoints));
 if(rxArea)rxArea.setAttribute("d",path(rxPoints)+" L 600 170 L 0 170 Z");
 if(txLine)txLine.setAttribute("d",path(txPoints));
 if(txArea)txArea.setAttribute("d",path(txPoints)+" L 600 170 L 0 170 Z");
 if(note)note.textContent="نرخ واقعی دریافت و ارسال · نمونه‌برداری هر ۵ ثانیه";
}
function fmtUptime(n){n=Math.max(0,Number(n)||0);const d=Math.floor(n/86400),h=Math.floor(n%86400/3600),m=Math.floor(n%3600/60);return (d?d+" روز ":"")+(h+" ساعت "+m+" دقیقه")}
function setMeter(id,pct){const el=$(id);if(!el)return;const bar=el.closest(".resource")?.querySelector(".meter i");if(bar)bar.style.width=Math.max(0,Math.min(100,Number(pct)||0))+"%"}
async function updateSystemMetrics(){
 try{
  const m=await api("/api/v1/system/metrics"),ram=m.ram||{},disk=m.disk||{},loc=m.location||{},net=m.network||{};systemMetrics=m;
  $("cpu-value").textContent=Number(m.cpu?.percent||0).toLocaleString("fa-IR")+"٪";
  $("cpu-model").textContent=(m.cores||"—")+" هسته · "+(m.arch||"");
  $("ram-value").textContent=Number(ram.percent||0).toLocaleString("fa-IR")+"٪";
  $("ram-detail").textContent=fmtBytes(ram.usedBytes)+" مصرف از "+fmtBytes(ram.totalBytes);
  $("disk-value").textContent=Number(disk.percent||0).toLocaleString("fa-IR")+"٪";
  $("disk-detail").textContent=fmtBytes(disk.usedBytes)+" مصرف از "+fmtBytes(disk.totalBytes);
  setMeter("cpu-value",m.cpu?.percent);setMeter("ram-value",ram.percent);setMeter("disk-value",disk.percent);
  $("os-value").textContent=m.os||"—";$("kernel-value").textContent=m.kernel||"—";$("uptime-value").textContent=fmtUptime(m.uptimeSeconds);$("cores-value").textContent=String(m.cores||"—");
  const city=loc.city||"",country=loc.country||"",code=String(loc.countryCode||"").toLowerCase();
  const flag=loc.flag||"🏳️";
  $("server-location").textContent=city||country||"موقعیت تنظیم نشده";
  $("server-country").textContent=country||"موقعیت جغرافیایی در تنظیمات سرور مشخص نشده";
  const flagEl=$("server-flag");if(flagEl)flagEl.textContent=flag;
  const landmark={
   nl:["https://images.unsplash.com/photo-1512470876302-972faa2aa9a4?auto=format&fit=crop&w=900&q=85","کانال‌های آمستردام · هلند"],
   de:["https://images.unsplash.com/photo-1560969184-10fe8719e047?auto=format&fit=crop&w=900&q=85","دروازه براندنبورگ · آلمان"],
   fr:["https://images.unsplash.com/photo-1511739001486-6bfe10ce785f?auto=format&fit=crop&w=900&q=85","برج ایفل · فرانسه"],
   us:["https://images.unsplash.com/photo-1496442226666-8d4d0e62e6e9?auto=format&fit=crop&w=900&q=85","نیویورک · ایالات متحده"],
   gb:["https://images.unsplash.com/photo-1513635269975-59663e0ac1ad?auto=format&fit=crop&w=900&q=85","لندن · بریتانیا"],
   tr:["https://images.unsplash.com/photo-1524231757912-21f4fe3a7200?auto=format&fit=crop&w=900&q=85","استانبول · ترکیه"],
   jp:["https://images.unsplash.com/photo-1493976040374-85c8e12f0c0e?auto=format&fit=crop&w=900&q=85","کیوتو · ژاپن"],
   sg:["https://images.unsplash.com/photo-1525625293386-3f8f99389edd?auto=format&fit=crop&w=900&q=85","مارینا بی · سنگاپور"],
   ir:["https://images.unsplash.com/photo-1577083552431-6e5fd01aa342?auto=format&fit=crop&w=900&q=85","میدان نقش جهان · ایران"],
   it:["https://images.unsplash.com/photo-1515542622106-78bda8ba0e5b?auto=format&fit=crop&w=900&q=85","کولوسئوم · ایتالیا"],
   es:["https://images.unsplash.com/photo-1539037116277-4db20889f2d4?auto=format&fit=crop&w=900&q=85","ساگرادا فامیلیا · اسپانیا"],
   ch:["https://images.unsplash.com/photo-1531366936337-7c912a4589a7?auto=format&fit=crop&w=900&q=85","کوه‌های آلپ · سوئیس"],
   at:["https://images.unsplash.com/photo-1516550893923-42d28e5677af?auto=format&fit=crop&w=900&q=85","وین · اتریش"],
   pl:["https://images.unsplash.com/photo-1519197924294-4ba991a11128?auto=format&fit=crop&w=900&q=85","شهر قدیم ورشو · لهستان"],
   ca:["https://images.unsplash.com/photo-1517935706615-2717063c2225?auto=format&fit=crop&w=900&q=85","برج CN · کانادا"],
   au:["https://images.unsplash.com/photo-1506973035872-a4dcc8a4f929?auto=format&fit=crop&w=900&q=85","خانه اپرای سیدنی · استرالیا"],
   ae:["https://images.unsplash.com/photo-1512453979798-5ea266f8880c?auto=format&fit=crop&w=900&q=85","برج خلیفه · امارات"],
   in:["https://images.unsplash.com/photo-1564507592333-c60657eea523?auto=format&fit=crop&w=900&q=85","تاج محل · هند"],
   cn:["https://images.unsplash.com/photo-1508804185872-d7badad00f7d?auto=format&fit=crop&w=900&q=85","دیوار بزرگ چین"],
   kr:["https://images.unsplash.com/photo-1538485399081-7c8a9a7a5a7a?auto=format&fit=crop&w=900&q=85","سئول · کره جنوبی"],
   br:["https://images.unsplash.com/photo-1483729558449-99ef09a8c325?auto=format&fit=crop&w=900&q=85","ریودوژانیرو · برزیل"],
   ru:["https://images.unsplash.com/photo-1513326738677-b964603b136d?auto=format&fit=crop&w=900&q=85","میدان سرخ · روسیه"],
   se:["https://images.unsplash.com/photo-1509356843151-3e7d96241e11?auto=format&fit=crop&w=900&q=85","استکهلم · سوئد"],
   fi:["https://images.unsplash.com/photo-1518837695005-2083093ee35b?auto=format&fit=crop&w=900&q=85","هلسینکی · فنلاند"]
  };
  const place=landmark[code],photo=$("country-landmark"),caption=$("country-photo-caption");
  if(place&&photo){photo.src=place[0];photo.hidden=false;if(caption)caption.textContent=place[1];}
  else {if(photo){photo.removeAttribute("src");photo.hidden=true;}if(caption)caption.textContent=country?("تصویر شاخص این کشور هنوز در کاتالوگ محلی نیست"): "موقعیت کشور تنظیم نشده";}
  $("geo-city").textContent="شهر: "+(city||"تنظیم نشده");
  $("geo-country").textContent="کشور: "+(country||"تنظیم نشده");
  $("geo-flag").textContent="پرچم: "+(loc.flag||"—");
  $("server-ip").textContent="IP: "+(loc.publicIP||"تنظیم نشده");
  $("server-provider").textContent="ISP: "+(loc.provider||"تنظیم نشده");
  const foot=document.querySelector(".traffic-foot");
  if(foot){const spans=foot.querySelectorAll("span");if(spans[0])spans[0].innerHTML="دانلود <b>"+formatRate(net.rxBytesPerSecond)+"</b>";if(spans[1])spans[1].innerHTML="آپلود <b>"+formatRate(net.txBytesPerSecond)+"</b>";if(spans[2])spans[2].innerHTML="کل ورودی <b>"+fmtBytes(net.rxTotalBytes)+"</b>";}
  renderNetworkChart(Number(net.rxBytesPerSecond),Number(net.txBytesPerSecond));
  void refreshWorldMap();
 }catch(e){systemMetrics=null;const n=$("cpu-model");if(n)n.textContent="دریافت اطلاعات سیستم ناموفق بود"}
}
async function refreshWorldMap(){
 const now=Date.now();if(now-worldMapUpdated<30000)return;worldMapUpdated=now;
 const routes=$("world-routes"),pins=$("world-nodes");if(!routes||!pins)return;
 routes.replaceChildren();pins.replaceChildren();
 const svgNS="http://www.w3.org/2000/svg";
 const point=(lat,lon)=>({x:450+(Number(lon)/180)*420,y:195-(Number(lat)/90)*175});
 const addPin=(x,y,label,kind)=>{const circle=document.createElementNS(svgNS,"circle");circle.setAttribute("cx",x);circle.setAttribute("cy",y);circle.setAttribute("r",kind==="server"?10:7);circle.setAttribute("class",kind==="server"?"map-server-pin":"map-node-pin");const title=document.createElementNS(svgNS,"title");title.textContent=label;circle.append(title);pins.append(circle)};
 try{const loc=systemMetrics?.location||{};let origin=null;
 if(Number.isFinite(Number(loc.latitude))&&Number.isFinite(Number(loc.longitude))&&(Number(loc.latitude)!==0||Number(loc.longitude)!==0)){origin=point(loc.latitude,loc.longitude);addPin(origin.x,origin.y,"موقعیت سرور اصلی","server")}
 const rows=await api("/api/v1/nodes/locations");
 for(const node of rows||[]){const p=point(node.latitude,node.longitude);addPin(p.x,p.y,(node.name||"Node")+" · "+(node.city||node.country||node.address),"node");if(origin){const path=document.createElementNS(svgNS,"path");path.setAttribute("d","M "+origin.x+" "+origin.y+" Q "+((origin.x+p.x)/2)+" "+(Math.min(origin.y,p.y)-35)+" "+p.x+" "+p.y);path.setAttribute("class","map-route-live");routes.append(path)}}
 }catch(e){worldMapUpdated=0}
}
function renderRecentConnections(){
 const target=$("recent-connections"),counter=$("online-count");
 if(!target)return;
 const rows=Array.isArray(clients)?clients.slice():[];
 const online=rows.filter(x=>x.online===true);
 if(counter)counter.textContent=online.length.toLocaleString("fa-IR");
 rows.sort((a,b)=>{
  const ao=a.online===true?1:0,bo=b.online===true?1:0;
  if(ao!==bo)return bo-ao;
  return Number(b.lastOnline||0)-Number(a.lastOnline||0);
 });
 target.replaceChildren();
 const shown=rows.slice(0,6);
 if(!shown.length){const empty=document.createElement("div");empty.className="recent-empty";empty.textContent=clientError?"دریافت اتصال‌ها از موتور ناموفق بود":"هنوز کاربری در موتور VPN ثبت نشده است";target.append(empty);return}
 for(const client of shown){
  const item=document.createElement("article");item.className="recent-client";
  const mark=document.createElement("span");mark.className="recent-status"+(client.online===true?" is-online":"");mark.textContent=client.online===true?"●":"○";
  const meta=document.createElement("div");meta.className="recent-meta";
  const name=document.createElement("b");name.textContent=client.email||client.username||"کاربر بدون نام";
  const detail=document.createElement("small");detail.textContent=(client.inboundName||"Inbound")+" · "+String(client.protocol||"").toUpperCase()+" · :"+(client.inboundPort||"—");
  meta.append(name,detail);
  const key=String(client.inboundId)+":"+String(client.identity),speed=liveSpeeds.get(key)||{};
  const rates=document.createElement("div");rates.className="recent-rates";
  const down=document.createElement("span");down.className="download";down.textContent="↓ "+formatRate(speed.down);
  const up=document.createElement("span");up.className="upload";up.textContent="↑ "+formatRate(speed.up);
  rates.append(down,up);item.append(mark,meta,rates);target.append(item);
 }
}
function setServiceState(name,ok,label){
 const icon=$("service-"+name+"-icon"),state=$("service-"+name+"-state");if(!icon||!state)return;
 icon.className=ok?"service-check":"service-wait";icon.textContent=ok?"✓":"!";state.textContent=label;
}
async function updateServiceHealth(){
 let panelOK=false;try{const h=await api("/api/v1/health");panelOK=h.ok===true}catch{}
 const engineOK=!engineError;
 setServiceState("panel",panelOK,panelOK?"متصل":"قطع ارتباط");
 setServiceState("engine",engineOK,engineOK?"API پاسخ‌گو":"قطع ارتباط / تنظیم نشده");
 let healthy=0,checked=nodes.slice(0,5);
 if(checked.length){const results=await Promise.allSettled(checked.map(n=>api("/api/v1/nodes/"+encodeURIComponent(n.id)+"/health")));healthy=results.filter(x=>x.status==="fulfilled").length}
 setServiceState("agent",healthy>0,checked.length?(healthy+"/"+checked.length+" نود پاسخ‌گو"):"نودی ثبت نشده");
 setServiceState("telemetry",!!systemMetrics,systemMetrics?"داده زنده دریافت شد":"داده در دسترس نیست");
}
async function loadAll(){nodes=await api("/api/v1/nodes");try{inbounds=await api("/api/v1/engine/inbounds");engineError=""}catch(e){inbounds=[];engineError=e.message}try{const next=await api("/api/v1/engine/clients");updateTrafficSamples(Array.isArray(next)?next:[]);clients=next;clientError=""}catch(e){clients=[];clientError=e.message}const o=await api("/api/v1/overview");await updateSystemMetrics();await updateServiceHealth();const clientRows=Array.isArray(clients)?clients:[];$("node-count").textContent=o.nodes.toLocaleString("fa-IR");const enabledInbounds=inbounds.filter(x=>x&&((x.enable===true)||(x.enable===1)||(x.enable==="true"))).length;$("inbound-count").textContent=enabledInbounds.toLocaleString("fa-IR");$("client-count").textContent=clientRows.length.toLocaleString("fa-IR");renderRecentConnections()}
function startLiveRefresh(){
 if(pollTimer!==null)return;
 pollTimer=setInterval(async()=>{
  if(pollBusy||document.hidden||$("app").classList.contains("hidden"))return;
  pollBusy=true;
  try{await loadAll();if(page==="clients")renderEngineClients()}
  catch(e){}
  finally{pollBusy=false}
 },5000);
}

async function loadResellerView(){
 resellerInfo=await api("/api/v1/reseller/me");
 inbounds=await api("/api/v1/reseller/inbounds");
 resellerClients=await api("/api/v1/reseller/clients");
 resellerSubscriptions=await api("/api/v1/reseller/subscriptions");
 clients=resellerClients;
}
function renderResellerDashboard(){
 const wrap=$("view");wrap.replaceChildren();wrap.classList.add("subscriptions-view");
 if(!resellerInfo){const p=document.createElement("div");p.className="empty";p.textContent="اطلاعات نماینده در دسترس نیست.";wrap.append(p);return}
 const hero=document.createElement("section");hero.className="subscription-hero";
 const intro=document.createElement("div");intro.className="subscription-intro";
 const eyebrow=document.createElement("small");eyebrow.textContent="AMIN RESELLER WORKSPACE";
 const title=document.createElement("h2");title.textContent="پنل فروش و مدیریت کاربران";
 const desc=document.createElement("p");desc.textContent="فقط اینباندهای اختصاص‌یافته و کاربرانی که با حساب شما ساخته شده‌اند نمایش داده می‌شوند.";
 intro.append(eyebrow,title,desc);
 const total=document.createElement("div");total.className="subscription-total";
 const available=document.createElement("strong");available.textContent=resellerInfo.unlimited?"∞":fmtBytes(resellerInfo.availableBytes||0);
 const caption=document.createElement("span");caption.textContent=resellerInfo.unlimited?"اعتبار نامحدود":"اعتبار باقی‌مانده";
 total.append(available,caption);hero.append(intro,total);wrap.append(hero);
 const summary=document.createElement("div");summary.className="subscription-toolbar";
 const info=document.createElement("div");info.innerHTML="<b>اعتبار مصرف‌شده: "+fmtBytes(resellerInfo.spentBytes||0)+"</b><small>اینباندهای مجاز: "+inbounds.length+" · کاربران اختصاصی: "+resellerClients.length+"</small>";
 const refresh=document.createElement("button");refresh.className="secondary";refresh.textContent="↻ تازه‌سازی";refresh.onclick=async()=>{try{await loadResellerView();render()}catch(e){alert(e.message)}};
 summary.append(info,refresh);wrap.append(summary);
 if(!resellerClients.length){const empty=document.createElement("div");empty.className="empty subscription-empty";empty.textContent="هنوز کاربری توسط شما ساخته نشده است. برای ایجاد اولین حساب VPN از دکمه افزودن کاربر استفاده کنید.";wrap.append(empty);return}
 const table=document.createElement("table");table.className="data-table";const head=document.createElement("thead"),hr=document.createElement("tr");
 ["نام کاربر","اینباند","پروتکل","وضعیت","مصرف","سهمیه","انقضا","اتصال"].forEach(x=>{const th=document.createElement("th");th.textContent=x;hr.append(th)});head.append(hr);table.append(head);
 const body=document.createElement("tbody");
 resellerClients.forEach(x=>{const tr=document.createElement("tr"),used=Number(x.up||0)+Number(x.down||0),expiry=Number(x.expiryTime)>0?new Date(Number(x.expiryTime)).toLocaleDateString("fa-IR"):"بدون انقضا",quota=Number(x.totalGB)>0?fmtBytes(x.totalGB):"نامحدود";
 [x.email||x.username||x.identity,x.inboundName||("#"+x.inboundId),String(x.protocol||"").toUpperCase(),x.enable===false?"غیرفعال":x.online===true?"آنلاین":"فعال",fmtBytes(used),quota,expiry].forEach(v=>{const td=document.createElement("td");td.textContent=String(v??"—");tr.append(td)});
 const td=document.createElement("td"),share=document.createElement("button"),sub=document.createElement("button"),edit=document.createElement("button"),del=document.createElement("button");share.className="primary";share.textContent="کد اتصال";share.onclick=()=>{const cfg=connectionConfig(x);if(cfg)showConnectionDialog(cfg,x.email||"کاربر");else alert("برای این پروتکل لینک استاندارد آماده نیست")};sub.className="secondary";sub.textContent="اشتراک";sub.disabled=!connectionConfig(x);sub.onclick=()=>createSubscription(x);edit.className="secondary";edit.textContent="ویرایش";edit.onclick=()=>openClientEditor(x);del.className="danger";del.textContent="حذف";del.onclick=async()=>{if(!confirm("این کاربر و دسترسی VPN او حذف شود؟ اعتبار مصرف‌نشده به حساب نماینده برمی‌گردد."))return;try{await api("/api/v1/reseller/clients/"+x.inboundId+"/"+encodeURIComponent(x.identity),{method:"DELETE",body:"{}"});await loadResellerView();render()}catch(e){alert(e.message)}};td.append(share,sub,edit,del);tr.append(td);body.append(tr)});
 table.append(body);wrap.append(table);
 if(resellerSubscriptions.length){const section=document.createElement("section");section.className="subscription-section";const heading=document.createElement("h3");heading.textContent="لینک‌های اشتراک شما";section.append(heading);const grid=document.createElement("div");grid.className="subscription-grid";resellerSubscriptions.forEach(sub=>{const card=document.createElement("article");card.className="subscription-card";const title=document.createElement("h3");title.textContent=sub.name||"اشتراک";const status=document.createElement("small");status.className="subscription-status"+(sub.status==="active"?"":" is-inactive");status.textContent=({active:"فعال",expired:"منقضی",disabled:"غیرفعال",missing:"کاربر حذف‌شده",unavailable:"موتور در دسترس نیست"})[sub.status]||"نامشخص";const meta=document.createElement("small");meta.className="muted";const quota=Number(sub.totalGB)>0?fmtBytes(sub.totalGB):"نامحدود";const expiry=Number(sub.expiryTime)>0?new Date(Number(sub.expiryTime)).toLocaleString():"بدون انقضا";meta.textContent="مصرف "+fmtBytes(Number(sub.usedBytes)||0)+" از "+quota+" · انقضا: "+expiry;const link=document.createElement("code");const url=window.location.origin+"/sub/"+encodeURIComponent(sub.token),pageUrl=window.location.origin+"/subscription/"+encodeURIComponent(sub.token);link.textContent=url;link.dir="ltr";const actions=document.createElement("div");actions.className="subscription-actions";const copy=document.createElement("button");copy.className="primary";copy.textContent="کپی لینک";copy.onclick=async()=>{const ok=await copyText(url);copy.textContent=ok?"کپی شد":"کپی نشد"};const revoke=document.createElement("button");revoke.className="danger";revoke.textContent="لغو اشتراک";revoke.onclick=async()=>{if(!confirm("این لینک اشتراک باطل شود؟"))return;try{await api("/api/v1/reseller/subscriptions/"+encodeURIComponent(sub.token),{method:"DELETE",body:"{}"});await loadResellerView();render()}catch(e){alert(e.message)}};const pageLink=document.createElement("a");pageLink.href=pageUrl;pageLink.target="_blank";pageLink.rel="noopener";pageLink.className="secondary";pageLink.textContent="صفحه وضعیت و QR";actions.append(copy,pageLink,revoke);card.append(title,status,meta,link,actions);grid.append(card)});section.append(grid);wrap.append(section)}
}

async function renderShopPage(){
 const wrap=$("view");wrap.replaceChildren();wrap.classList.add("subscriptions-view");
 try{const values=await Promise.all([api("/api/v1/shop/plans"),api("/api/v1/shop/orders")]);shopPlans=values[0]||[];shopOrders=values[1]||[]}catch(e){const p=document.createElement("div");p.className="empty";p.textContent="دریافت اطلاعات فروشگاه ناموفق بود: "+e.message;wrap.append(p);return}
 const head=document.createElement("section");head.className="subscription-hero";const intro=document.createElement("div");intro.className="subscription-intro";const eyebrow=document.createElement("small");eyebrow.textContent="AMIN TELEGRAM SHOP";const title=document.createElement("h2");title.textContent="فروشگاه و سفارش‌های تلگرام";const desc=document.createElement("p");desc.textContent="پلن‌ها را تعریف کنید، رسیدها را بررسی کنید و پس از تأیید، ساخت کاربر و اشتراک به‌صورت خودکار انجام می‌شود.";intro.append(eyebrow,title,desc);const total=document.createElement("div");total.className="subscription-total";const n=document.createElement("strong");n.textContent=String(shopOrders.filter(x=>x.status==="awaiting_review").length);const cap=document.createElement("span");cap.textContent="در انتظار بررسی";total.append(n,cap);head.append(intro,total);wrap.append(head);
 const toolbar=document.createElement("div");toolbar.className="subscription-toolbar";const info=document.createElement("div");info.innerHTML="<b>"+shopPlans.length+" پلن فروش · "+shopOrders.length+" سفارش</b><small>تأیید پرداخت فعلاً دستی و بر اساس رسید تلگرام است.</small>";const refresh=document.createElement("button");refresh.className="secondary";refresh.textContent="↻ تازه‌سازی";refresh.onclick=()=>renderShopPage();toolbar.append(info,refresh);wrap.append(toolbar);
 const planTitle=document.createElement("h3");planTitle.textContent="پلن‌های فروش";wrap.append(planTitle);
 if(!shopPlans.length){const empty=document.createElement("div");empty.className="empty";empty.textContent="هنوز پلنی تعریف نشده است.";wrap.append(empty)}else{const grid=document.createElement("div");grid.className="subscription-grid";shopPlans.forEach(p=>{const card=document.createElement("article");card.className="subscription-card";const name=document.createElement("h3");name.textContent=p.name;const meta=document.createElement("small");meta.textContent=String(p.protocol||"").toUpperCase()+" · Inbound #"+p.inboundId+" · "+fmtBytes(p.quotaBytes)+" · "+p.durationDays+" روز";const price=document.createElement("b");price.textContent=(Number(p.priceMinor)/100).toFixed(2)+" "+p.currency;const status=document.createElement("span");status.className="subscription-status"+(p.enabled?"":" is-inactive");status.textContent=p.enabled?"فعال":"غیرفعال";const actions=document.createElement("div");actions.className="subscription-actions";const edit=document.createElement("button");edit.className="secondary";edit.textContent="ویرایش";edit.onclick=()=>openShopPlanForm(p);const toggle=document.createElement("button");toggle.className=p.enabled?"danger":"primary";toggle.textContent=p.enabled?"غیرفعال‌سازی":"فعال‌سازی";toggle.onclick=async()=>{try{await api("/api/v1/shop/plans/"+encodeURIComponent(p.id),{method:"PATCH",body:JSON.stringify({enabled:!p.enabled})});await renderShopPage()}catch(e){alert(e.message)}};actions.append(edit,toggle);card.append(name,meta,price,status,actions);grid.append(card)});wrap.append(grid)}
 const orderTitle=document.createElement("h3");orderTitle.textContent="سفارش‌ها و رسیدهای پرداخت";wrap.append(orderTitle);
 if(!shopOrders.length){const empty=document.createElement("div");empty.className="empty";empty.textContent="هنوز سفارشی ثبت نشده است.";wrap.append(empty);return}
 const table=document.createElement("table");table.className="data-table";const thead=document.createElement("thead"),hr=document.createElement("tr");["شناسه سفارش","کاربر تلگرام","پلن","مبلغ","وضعیت","رسید","عملیات"].forEach(x=>{const th=document.createElement("th");th.textContent=x;hr.append(th)});thead.append(hr);table.append(thead);const body=document.createElement("tbody");
 const labels={awaiting_receipt:"در انتظار رسید",awaiting_review:"در انتظار بررسی",provisioning:"در حال ساخت",provisioning_failed:"خطای ساخت",delivered:"تحویل شد",rejected:"رد شد"};
 shopOrders.slice().reverse().forEach(o=>{const tr=document.createElement("tr");const receipt=document.createElement("td");receipt.textContent=o.receiptFileId?String(o.receiptFileId).slice(0,28)+(String(o.receiptFileId).length>28?"…":""):"—";receipt.title=o.receiptCaption||"";[String(o.id||"").slice(0,10),String(o.telegramUsername||o.telegramUserId),o.planName,(Number(o.priceMinor)/100).toFixed(2)+" "+o.currency,labels[o.status]||o.status].forEach(v=>{const td=document.createElement("td");td.textContent=String(v??"—");tr.append(td)});tr.append(receipt);const actions=document.createElement("td");if(["awaiting_review","provisioning_failed"].includes(o.status)){const approve=document.createElement("button");approve.className="primary";approve.textContent=o.status==="provisioning_failed"?"تلاش مجدد":"تأیید و ساخت";approve.onclick=async()=>{approve.disabled=true;try{const result=await api("/api/v1/shop/orders/"+encodeURIComponent(o.id)+"/approve",{method:"POST",body:"{}"});if(result.subscriptionUrl)alert("اشتراک ساخته شد:\n"+result.subscriptionUrl);await renderShopPage()}catch(e){alert(e.message);approve.disabled=false;await renderShopPage()}};actions.append(approve)}
 if(["awaiting_receipt","awaiting_review"].includes(o.status)){const reject=document.createElement("button");reject.className="danger";reject.textContent="رد سفارش";reject.onclick=async()=>{const reason=prompt("دلیل رد رسید (اختیاری):","");if(reason===null)return;try{await api("/api/v1/shop/orders/"+encodeURIComponent(o.id)+"/reject",{method:"POST",body:JSON.stringify({reason})});await renderShopPage()}catch(e){alert(e.message)}};actions.append(reject)}
 if(o.status==="delivered"&&o.subscriptionToken){const copy=document.createElement("button");copy.className="secondary";copy.textContent="کپی اشتراک";copy.onclick=async()=>{const url=window.location.origin+"/sub/"+o.subscriptionToken;const ok=await copyText(url);copy.textContent=ok?"کپی شد":"کپی نشد"};actions.append(copy)}
 if(o.error){const note=document.createElement("small");note.textContent=o.error;actions.append(note)}
 tr.append(actions);body.append(tr)});
 table.append(body);wrap.append(table)
}
async function openShopPlanForm(existing=null){
 const isEdit=!!existing;$("modal-error").textContent="";$("modal-title").textContent=isEdit?"ویرایش پلن فروش":"ساخت پلن فروش تلگرام";
 let inbounds=[];if(!isEdit){try{inbounds=await api("/api/v1/resellers/inbounds")}catch(e){$("modal-error").textContent="دریافت اینباندها ناموفق بود: "+e.message;return}}
 const form=$("data-form");
 if(isEdit){form.innerHTML='<div class="form-grid"><label class="field">نام پلن<input name="name" required></label><label class="field">توضیحات<input name="description"></label><label class="field">سهمیه (GB)<input name="quotaGb" type="number" min="0.1" step="0.1" required></label><label class="field">مدت (روز)<input name="durationDays" type="number" min="1" required></label><label class="field">قیمت (واحد خرد پول)<input name="priceMinor" type="number" min="0" required></label></div><label class="field check-field"><input name="enabled" type="checkbox"> پلن فعال باشد</label><button class="primary" type="submit">ذخیره تغییرات</button>';form.elements.name.value=existing.name;form.elements.description.value=existing.description||"";form.elements.quotaGb.value=Number(existing.quotaBytes)/1073741824;form.elements.durationDays.value=existing.durationDays;form.elements.priceMinor.value=existing.priceMinor;form.elements.enabled.checked=!!existing.enabled}
 else{const supported=inbounds.filter(x=>["vless","vmess","trojan","shadowsocks","anytls","tuic","hysteria"].includes(String(x.protocol||"").toLowerCase()));if(!supported.length){$("modal-error").textContent="هیچ اینباند سازگار با لینک اشتراک فروشگاه پیدا نشد.";return}form.innerHTML='<div class="form-grid"><label class="field">نام پلن<input name="name" required></label><label class="field">توضیحات<input name="description"></label><label class="field">اینباند<select name="inboundId" required></select></label><label class="field">سهمیه (GB)<input name="quotaGb" type="number" min="0.1" step="0.1" value="1" required></label><label class="field">مدت (روز)<input name="durationDays" type="number" min="1" value="30" required></label><label class="field">قیمت (واحد خرد پول)<input name="priceMinor" type="number" min="0" value="500" required></label><label class="field">ارز<input name="currency" maxlength="8" value="EUR" required></label></div><button class="primary" type="submit">ایجاد پلن</button>';supported.forEach(x=>{const o=document.createElement("option");o.value=String(x.id);o.textContent=(x.remark||("Inbound #"+x.id))+" · "+String(x.protocol).toUpperCase();form.elements.inboundId.append(o)})}
 $("modal").classList.remove("hidden");
 form.onsubmit=async e=>{e.preventDefault();$("modal-error").textContent="";const body={name:form.elements.name.value.trim(),description:form.elements.description.value.trim(),quotaBytes:Math.round(Number(form.elements.quotaGb.value)*1073741824),durationDays:Number(form.elements.durationDays.value),priceMinor:Number(form.elements.priceMinor.value)};if(isEdit)body.enabled=form.elements.enabled.checked;else{const selected=inbounds.find(x=>Number(x.id)===Number(form.elements.inboundId.value));body.inboundId=Number(form.elements.inboundId.value);body.protocol=selected.protocol;body.currency=form.elements.currency.value.trim().toUpperCase();body.enabled=true}try{await api(isEdit?"/api/v1/shop/plans/"+encodeURIComponent(existing.id):"/api/v1/shop/plans",{method:isEdit?"PATCH":"POST",body:JSON.stringify(body)});$("modal").classList.add("hidden");await renderShopPage()}catch(err){$("modal-error").textContent=err.message}}
}

async function renderResellersPage(){
 const wrap=$("view");wrap.replaceChildren();wrap.classList.add("subscriptions-view");
 let rows=[];try{rows=await api("/api/v1/resellers");resellerList=Array.isArray(rows)?rows:[]}catch(e){const p=document.createElement("div");p.className="empty";p.textContent="دریافت نمایندگان ناموفق بود: "+e.message;wrap.append(p);return}
 const hero=document.createElement("section");hero.className="subscription-hero";const intro=document.createElement("div");intro.className="subscription-intro";const eyebrow=document.createElement("small");eyebrow.textContent="AMIN RESELLER CONTROL";const title=document.createElement("h2");title.textContent="مدیریت نمایندگان فروش";const desc=document.createElement("p");desc.textContent="حساب نماینده، اعتبار ترافیک، حداقل سهمیه و اینباندهای مجاز را مدیریت کنید.";intro.append(eyebrow,title,desc);const total=document.createElement("div");total.className="subscription-total";const n=document.createElement("strong");n.textContent=String(rows.length);const cap=document.createElement("span");cap.textContent="نماینده";total.append(n,cap);hero.append(intro,total);wrap.append(hero);
 if(!rows.length){const empty=document.createElement("div");empty.className="empty subscription-empty";empty.textContent="هنوز نماینده‌ای ایجاد نشده است.";wrap.append(empty);return}
 const grid=document.createElement("div");grid.className="subscription-grid";
 rows.forEach(v=>{const card=document.createElement("article");card.className="subscription-card";const top=document.createElement("div");top.className="subscription-card-top";const icon=document.createElement("span");icon.className="subscription-icon";icon.textContent="♙";const meta=document.createElement("div");meta.className="subscription-meta";const name=document.createElement("h3");name.textContent=v.nickname?v.username+" · "+v.nickname:v.username;const state=document.createElement("small");state.textContent=(v.enable?"فعال":"غیرفعال")+" · "+(v.inboundIds?.length||0)+" اینباند";meta.append(name,state);const status=document.createElement("span");status.className="subscription-status"+(v.enable?"":" is-inactive");status.textContent=v.enable?"فعال":"غیرفعال";top.append(icon,meta,status);const details=document.createElement("div");details.className="subscription-link";const balance=document.createElement("b");balance.textContent=v.unlimited?"اعتبار نامحدود":"مصرف "+fmtBytes(v.spentBytes||0)+" از "+fmtBytes(v.allowanceBytes||0);const available=document.createElement("small");available.textContent=v.unlimited?"محدودیت اعتبار ندارد":"باقی‌مانده: "+fmtBytes(v.availableBytes||0);const rules=document.createElement("small");rules.textContent="روز به‌ازای GB: "+(v.daysPerGb||0)+" · حداقل ساخت: "+(v.minCreateGb||0)+" GB · حداقل افزایش: "+(v.minAddGb||0)+" GB";details.append(balance,available,rules);const actions=document.createElement("div");actions.className="subscription-actions";const edit=document.createElement("button");edit.className="primary";edit.textContent="ویرایش";edit.onclick=()=>openResellerForm(v);const recharge=document.createElement("button");recharge.className="secondary";recharge.textContent="شارژ اعتبار";recharge.onclick=async()=>{const amount=prompt("مقدار شارژ یا کسر اعتبار بر حسب GB را وارد کنید (برای کسر عدد منفی):","10");if(amount===null)return;const gb=Number(amount);if(!Number.isFinite(gb)||gb===0){alert("مقدار نامعتبر است");return}try{await api("/api/v1/resellers/"+encodeURIComponent(v.id)+"/recharge",{method:"POST",body:JSON.stringify({deltaBytes:Math.round(gb*1073741824)})});await renderResellersPage()}catch(e){alert(e.message)}};const del=document.createElement("button");del.className="danger";del.textContent="حذف";del.onclick=async()=>{if(!confirm("نماینده حذف شود؟ اگر هنوز کاربر اختصاصی دارد ابتدا باید حساب‌هایش تعیین تکلیف شوند."))return;try{await api("/api/v1/resellers/"+encodeURIComponent(v.id),{method:"DELETE",body:"{}"});await renderResellersPage()}catch(e){alert(e.message)}};actions.append(edit,recharge,del);card.append(top,details,actions);grid.append(card)});
 wrap.append(grid)
}
async function openResellerForm(existing=null){
 const isEdit=!!existing;$("modal-error").textContent="";$("modal-title").textContent=isEdit?"ویرایش نماینده فروش":"ایجاد نماینده فروش";
 let choices=[];let inboundLookupFailed=false;try{choices=await api("/api/v1/resellers/inbounds")}catch(e){inboundLookupFailed=true;if(isEdit)choices=(existing.inboundIds||[]).map(id=>({id,name:"Inbound #"+id,protocol:"",port:""}))}
 const form=$("data-form");form.innerHTML='<div class="form-grid">'+(isEdit?'':'<label class="field">نام کاربری<input name="username" required minlength="3" maxlength="64"></label><label class="field">رمز عبور اولیه<input name="password" type="password" required minlength="12" maxlength="256"></label>')+'<label class="field">نام نمایشی<input name="nickname" maxlength="80"></label>'+(isEdit?'<label class="field">رمز جدید (اختیاری)<input name="password" type="password" minlength="12" maxlength="256" placeholder="خالی = بدون تغییر"></label>':'<label class="field">اعتبار اولیه (GB)<input name="allowanceGb" type="number" min="0" step="0.1" value="10"></label>')+'<label class="field">روز به‌ازای هر GB (۰ = انتخاب آزاد)<input name="daysPerGb" type="number" min="0" step="1" value="0"></label><label class="field">حداقل سهمیه ساخت (GB)<input name="minCreateGb" type="number" min="0" step="1" value="0"></label><label class="field">حداقل افزایش سهمیه (GB)<input name="minAddGb" type="number" min="0" step="1" value="0"></label></div><div class="inbound-section"><h4>دسترسی‌ها</h4><label class="field check-field"><input name="enable" type="checkbox" checked> حساب فعال باشد</label><label class="field check-field"><input name="unlimited" type="checkbox"> اعتبار نامحدود</label><label class="field check-field"><input name="allowExternalProxy" type="checkbox"> اجازه External Proxy</label><div id="reseller-inbound-options" class="form-grid"></div></div><button class="primary" type="submit">ذخیره نماینده</button>';
 const set=(name,value)=>{const el=form.elements.namedItem(name);if(el)el.value=value??""};
 set("nickname",existing?.nickname||"");set("daysPerGb",existing?.daysPerGb||0);set("minCreateGb",existing?.minCreateGb||0);set("minAddGb",existing?.minAddGb||0);
 if(existing){form.elements.enable.checked=!!existing.enable;form.elements.unlimited.checked=!!existing.unlimited;form.elements.allowExternalProxy.checked=!!existing.allowExternalProxy}
 const options=form.querySelector("#reseller-inbound-options");
 if(inboundLookupFailed||!choices.length){const note=document.createElement("p");note.className="muted";note.textContent=inboundLookupFailed?"فهرست اینباندها دریافت نشد؛ دسترسی‌های فعلی حفظ شده‌اند. برای تغییر آن‌ها اتصال موتور را بررسی کنید.":"برای اختصاص اینباند، موتور VPN باید در دسترس باشد.";options.append(note)}
 choices.forEach(v=>{const label=document.createElement("label");label.className="field check-field";const input=document.createElement("input");input.type="checkbox";input.name="inboundIds";input.value=String(v.id);input.checked=!!existing?.inboundIds?.includes(Number(v.id));const text=document.createElement("span");text.textContent=(v.name||("Inbound #"+v.id))+" · "+String(v.protocol||"").toUpperCase()+" · "+v.port;label.append(input,text);options.append(label)});
 $("modal").classList.remove("hidden");
 form.onsubmit=async e=>{e.preventDefault();$("modal-error").textContent="";const body={nickname:form.elements.nickname.value.trim(),daysPerGb:Number(form.elements.daysPerGb.value)||0,minCreateGb:Number(form.elements.minCreateGb.value)||0,minAddGb:Number(form.elements.minAddGb.value)||0,enable:form.elements.enable.checked,unlimited:form.elements.unlimited.checked,allowExternalProxy:form.elements.allowExternalProxy.checked,inboundIds:[...form.querySelectorAll('input[name="inboundIds"]:checked')].map(x=>Number(x.value))};if(form.elements.password?.value)body.password=form.elements.password.value;if(!isEdit){body.username=form.elements.username.value.trim();body.password=form.elements.password.value;body.allowanceBytes=Math.round((Number(form.elements.allowanceGb.value)||0)*1073741824)}try{await api(isEdit?"/api/v1/resellers/"+encodeURIComponent(existing.id):"/api/v1/resellers",{method:isEdit?"PATCH":"POST",body:JSON.stringify(body)});$("modal").classList.add("hidden");await renderResellersPage()}catch(err){$("modal-error").textContent=err.message}}
}

function render(){
 document.querySelectorAll(".nav").forEach(b=>b.classList.toggle("active",b.dataset.page===page));
 const titles={overview:"نمای کلی",nodes:"سرورها و نودها",inbounds:"اینباندها",clients:"کاربران",subscriptions:"اشتراک‌ها",resellers:"مدیریت نمایندگان",shop:"فروشگاه تلگرام",reseller:"پنل فروش من",protocols:"پروتکل‌ها"};
 $("page-title").textContent=titles[page]||"AMIN PANEL";
 $("section-title").textContent=page==="overview"?"مدیریت شبکه":titles[page];
 const canAdd=["nodes","inbounds","clients","resellers","shop","reseller"].includes(page)&&!(page==="nodes"&&!!activeNode);
 $("add-action").classList.toggle("hidden",!canAdd);
 $("add-action").textContent=page==="nodes"?"＋ افزودن نود":page==="clients"||page==="reseller"?"＋ افزودن کاربر":page==="resellers"?"＋ افزودن نماینده":page==="shop"?"＋ افزودن پلن فروش":"＋ افزودن اینباند";
 const notice=$("notice");
 notice.classList.toggle("hidden",!["overview","inbounds","nodes"].includes(page));
 if(page==="overview") notice.textContent="موتور VPN همراه AMIN PANEL نصب و به‌صورت سرویس مستقل مدیریت می‌شود؛ API مدیریتی آن فقط روی localhost در دسترس است و آزمون اتصال واقعی همه پروتکل‌ها باید روی سرور انجام شود.";
 else if(page==="inbounds") notice.textContent="عملیات اینباندها مستقیماً از طریق API موتور همراه AMIN PANEL انجام می‌شود. تغییر پروتکل یک Inbound به‌صورت درجا مجاز نیست.";
 else if(page==="nodes") notice.textContent="وضعیت نودها و Agent از پاسخ واقعی سرویس دریافت می‌شود.";
 $("protocol-grid").classList.toggle("hidden",page!=="protocols");
 $("view").classList.toggle("hidden",page==="protocols"||page==="overview");
 document.querySelectorAll(".hero,.stats,.dashboard-grid").forEach(el=>el.classList.toggle("hidden",page!=="overview"));
 if(page==="protocols"){renderProtocols();return}
 if(page==="overview")return;
 if(page==="nodes")renderNodes();
 else if(page==="inbounds")renderEngineInbounds();
 else if(page==="clients")renderEngineClients();
 else if(page==="subscriptions")renderSubscriptions();
 else if(page==="resellers")void renderResellersPage();
 else if(page==="shop")void renderShopPage();
 else if(page==="reseller")renderResellerDashboard();
}
function renderNodes(){
 if(activeNode){renderNodeInbounds();return}
 const wrap=$("view");wrap.replaceChildren();
 if(!nodes.length){const p=document.createElement("div");p.className="empty";p.textContent="هنوز نودی ثبت نشده است.";wrap.append(p);return}
 const t=document.createElement("table");t.className="data-table";
 const h=document.createElement("thead"),hr=document.createElement("tr");
 ["نام نود","IP نمایشی","Agent endpoint","وضعیت","آخرین بررسی","نسخه Agent","عملیات"].forEach(v=>{const th=document.createElement("th");th.textContent=v;hr.append(th)});h.append(hr);t.append(h);
 const b=document.createElement("tbody");
 nodes.forEach(n=>{
  const tr=document.createElement("tr"),host=n.agentAddress||n.address;
  const last=n.lastSeen?new Date(n.lastSeen).toLocaleString("fa-IR"):"—";
  [n.name,n.address,(n.agentTLS?"https://":"http://")+host+":"+n.agentPort,n.status,last,n.agentVersion||"—"].forEach(v=>{const td=document.createElement("td");td.textContent=String(v??"—");tr.append(td)});
  const td=document.createElement("td"),manage=document.createElement("button"),btn=document.createElement("button"),del=document.createElement("button");
  manage.className="primary";manage.textContent="مدیریت اینباندها";manage.addEventListener("click",()=>openNodeManagement(n));
  btn.textContent="بررسی سلامت";
  btn.addEventListener("click",async()=>{btn.disabled=true;btn.textContent="در حال بررسی…";try{await api("/api/v1/nodes/"+encodeURIComponent(n.id)+"/health");nodes=await api("/api/v1/nodes");renderNodes()}catch(e){alert(e.message);nodes=await api("/api/v1/nodes");renderNodes()}});
  del.textContent="حذف ثبت";del.addEventListener("click",async()=>{if(!confirm("فقط اطلاعات ثبت‌شده این نود از پنل حذف شود؟ سرویس Agent روی سرور راه‌دور دست‌نخورده می‌ماند."))return;try{await api("/api/v1/nodes/"+encodeURIComponent(n.id),{method:"DELETE",body:"{}"});nodes=await api("/api/v1/nodes");renderNodes()}catch(e){alert(e.message)}});
  td.append(manage,btn,del);tr.append(td);b.append(tr);
 });
 t.append(b);wrap.append(t);
}
async function openNodeManagement(node){
 activeNode=node;nodeCapabilities=null;nodeSystem=null;remoteInbounds=[];
 try{
  const base="/api/v1/node-agent/"+encodeURIComponent(node.id);
  [nodeCapabilities,nodeSystem,remoteInbounds]=await Promise.all([api(base+"/capabilities"),api(base+"/system"),api(base+"/inbounds")]);
  renderNodeInbounds();
 }catch(e){activeNode=null;alert("اتصال مدیریتی نود برقرار نشد: "+e.message);renderNodes()}
}
function nodeToolbar(title,backLabel,backAction,addLabel,addAction){
 const wrap=$("view"),bar=document.createElement("div");bar.className="page-head";
 const left=document.createElement("div"),h=document.createElement("h2");h.textContent=title;left.append(h);
 const right=document.createElement("div"),back=document.createElement("button"),add=document.createElement("button");
 back.textContent=backLabel;back.addEventListener("click",backAction);add.className="primary";add.textContent=addLabel;add.addEventListener("click",addAction);
 right.append(back,add);bar.append(left,right);wrap.append(bar);
}
function renderNodeInbounds(){
 const wrap=$("view");wrap.replaceChildren();
 if(!activeNode){renderNodes();return}
 nodeToolbar("مدیریت نود: "+activeNode.name,"بازگشت به نودها",()=>{activeNode=null;renderNodes()},"＋ افزودن اینباند",openNodeInboundForm);
 const info=document.createElement("div");info.className="notice";
 info.textContent="Agent "+(nodeCapabilities?.agentVersion||activeNode.agentVersion||"—")+" · Xray: "+(nodeCapabilities?.xrayManagement?"فعال":"غیرفعال")+" · "+(nodeSystem?.os||"—")+"/"+(nodeSystem?.arch||"—")+" · "+(nodeSystem?.goVersion||"")+" · uptime: "+(nodeSystem?.uptimeSeconds??"—")+"s · سهمیه/انقضا در Agent فعلاً پشتیبانی نمی‌شود.";
 wrap.append(info);
 if(!Array.isArray(remoteInbounds)||!remoteInbounds.length){const p=document.createElement("div");p.className="empty";p.textContent="روی این نود هنوز Inbound ثبت نشده است.";wrap.append(p);return}
 const t=document.createElement("table");t.className="data-table";const h=document.createElement("thead"),hr=document.createElement("tr");
 ["Tag","پروتکل","پورت","کاربران","عملیات"].forEach(v=>{const th=document.createElement("th");th.textContent=v;hr.append(th)});h.append(hr);t.append(h);
 const b=document.createElement("tbody");
 remoteInbounds.forEach(inbound=>{
  const tr=document.createElement("tr"),settings=parseEngineJSON(inbound.settings,{}),users=Array.isArray(settings.clients)?settings.clients:[];
  [inbound.tag,inbound.protocol,inbound.port,users.length].forEach(v=>{const td=document.createElement("td");td.textContent=String(v??"—");tr.append(td)});
  const td=document.createElement("td"),usersBtn=document.createElement("button"),del=document.createElement("button");
  usersBtn.className="primary";usersBtn.textContent="مدیریت کاربران";usersBtn.addEventListener("click",()=>renderNodeClients(inbound));
  del.textContent="حذف Inbound";del.addEventListener("click",async()=>{if(!confirm("اینباند "+inbound.tag+" و همه کاربران آن حذف شود؟"))return;try{await api("/api/v1/node-agent/"+encodeURIComponent(activeNode.id)+"/inbounds/"+encodeURIComponent(inbound.tag),{method:"DELETE",body:"{}"});remoteInbounds=await api("/api/v1/node-agent/"+encodeURIComponent(activeNode.id)+"/inbounds");renderNodeInbounds()}catch(e){alert(e.message)}});
  td.append(usersBtn,del);tr.append(td);b.append(tr);
 });
 t.append(b);wrap.append(t);
}
function renderNodeClients(inbound){
 const wrap=$("view");wrap.replaceChildren();
 nodeToolbar("کاربران "+inbound.tag,"بازگشت به Inboundها",renderNodeInbounds,"＋ افزودن کاربر",()=>openNodeClientForm(inbound));
 const settings=parseEngineJSON(inbound.settings,{}),users=Array.isArray(settings.clients)?settings.clients:[];
 const note=document.createElement("div");note.className="notice";note.textContent="Agent راه‌دور فقط ساخت و حذف کاربران پایه را پشتیبانی می‌کند؛ سهمیه حجم، تاریخ انقضا، QR و لینک اشتراک در این نسخه پیاده‌سازی نشده است.";wrap.append(note);
 if(!users.length){const p=document.createElement("div");p.className="empty";p.textContent="کاربری در این Inbound وجود ندارد.";wrap.append(p);return}
 const t=document.createElement("table");t.className="data-table";const h=document.createElement("thead"),hr=document.createElement("tr");
 ["ایمیل","شناسه / رمز","عملیات"].forEach(v=>{const th=document.createElement("th");th.textContent=v;hr.append(th)});h.append(hr);t.append(h);
 const b=document.createElement("tbody");
 users.forEach(user=>{
  const tr=document.createElement("tr"),email=String(user.email||"—"),credential=String(user.id||user.password||"—");
  [email,credential].forEach(v=>{const td=document.createElement("td");td.textContent=v;tr.append(td)});
  const td=document.createElement("td"),del=document.createElement("button");del.textContent="حذف کاربر";
  del.addEventListener("click",async()=>{if(!confirm("کاربر "+email+" از این Inbound حذف شود؟"))return;try{await api("/api/v1/node-agent/"+encodeURIComponent(activeNode.id)+"/inbounds/"+encodeURIComponent(inbound.tag)+"/clients?email="+encodeURIComponent(email),{method:"DELETE",body:"{}"});remoteInbounds=await api("/api/v1/node-agent/"+encodeURIComponent(activeNode.id)+"/inbounds");const updated=remoteInbounds.find(x=>x.tag===inbound.tag);if(updated)renderNodeClients(updated);else renderNodeInbounds()}catch(e){alert(e.message)}});
  td.append(del);tr.append(td);b.append(tr);
 });
 t.append(b);wrap.append(t);
}
function openNodeInboundForm(){
 if(!activeNode)return;
 $("modal-error").textContent="";$("modal-title").textContent="ساخت Inbound روی "+activeNode.name;
 const protocols=["vless","vmess","trojan","shadowsocks"];
 $("data-form").innerHTML=field("Tag","tag")+field("پورت","port","number",true,'min="1" max="65535"')+field("Listen IP","listen","text",false,'value="0.0.0.0"')+'<label class="field">پروتکل<select name="protocol">'+protocols.map(p=>'<option value="'+p+'">'+p.toUpperCase()+'</option>').join("")+'</select></label><label class="field">Settings JSON<textarea name="settings" rows="6"></textarea></label><label class="field">Stream Settings JSON<textarea name="streamSettings" rows="5"></textarea></label><label class="field">Sniffing JSON<textarea name="sniffing" rows="3"></textarea></label><button class="primary" type="submit">ساخت روی نود</button>';
 const picker=$("data-form").elements.protocol,apply=()=>{const d=inboundDefaults(picker.value);$("data-form").elements.settings.value=JSON.stringify(d.settings,null,2);$("data-form").elements.streamSettings.value=JSON.stringify(d.streamSettings,null,2);$("data-form").elements.sniffing.value=JSON.stringify(d.sniffing,null,2)};
 picker.addEventListener("change",apply);apply();
 $("modal").classList.remove("hidden");
 $("data-form").onsubmit=async e=>{e.preventDefault();const obj=Object.fromEntries(new FormData(e.target).entries());try{const body={tag:obj.tag,port:Number(obj.port),listen:obj.listen||"0.0.0.0",protocol:obj.protocol,settings:JSON.parse(obj.settings||"{}"),streamSettings:JSON.parse(obj.streamSettings||"{}"),sniffing:JSON.parse(obj.sniffing||"{}")};await api("/api/v1/node-agent/"+encodeURIComponent(activeNode.id)+"/inbounds",{method:"POST",body:JSON.stringify(body)});$("modal").classList.add("hidden");remoteInbounds=await api("/api/v1/node-agent/"+encodeURIComponent(activeNode.id)+"/inbounds");renderNodeInbounds()}catch(err){$("modal-error").textContent=err.message||"تنظیمات JSON معتبر نیست"}};
}
function openNodeClientForm(inbound){
 const protocol=String(inbound.protocol||"").toLowerCase();
 if(!["vless","vmess","trojan","shadowsocks"].includes(protocol)){alert("این Agent فقط VLESS، VMess، Trojan و Shadowsocks را برای مدیریت کاربر پشتیبانی می‌کند.");return}
 $("modal-error").textContent="";$("modal-title").textContent="افزودن کاربر روی "+inbound.tag;
 const credentialField=["vless","vmess"].includes(protocol)?field("UUID کاربر","id","text",true,'value="'+randomUUID()+'"'):field("رمز کاربر","password","text",true,'value="'+randomToken(24)+'"');
 $("data-form").innerHTML=field("ایمیل / نام کاربر","email")+credentialField+(["vless","vmess"].includes(protocol)?field("Flow (اختیاری)","flow","text",false):"")+'<p class="muted">این Agent سهمیه حجم و تاریخ انقضا اعمال نمی‌کند.</p><button class="primary" type="submit">ساخت کاربر</button>';
 $("modal").classList.remove("hidden");
 $("data-form").onsubmit=async e=>{e.preventDefault();const f=e.target,body={email:f.elements.email.value.trim()};if(["vless","vmess"].includes(protocol)){body.id=f.elements.id.value.trim();body.level=0;body.alterId=0;body.flow=f.elements.flow?.value||"";body.security="auto"}else{body.password=f.elements.password.value;body.level=0}try{await api("/api/v1/node-agent/"+encodeURIComponent(activeNode.id)+"/inbounds/"+encodeURIComponent(inbound.tag)+"/clients",{method:"POST",body:JSON.stringify(body)});$("modal").classList.add("hidden");alert("کاربر ساخته شد.\nایمیل: "+body.email+"\n"+(body.id?"UUID: "+body.id:"رمز: "+body.password));remoteInbounds=await api("/api/v1/node-agent/"+encodeURIComponent(activeNode.id)+"/inbounds");const updated=remoteInbounds.find(x=>x.tag===inbound.tag);if(updated)renderNodeClients(updated)}catch(err){$("modal-error").textContent=err.message}};
}
function table(head,rows){const wrap=$("view");wrap.replaceChildren();if(!rows.length){const p=document.createElement("div");p.className="empty";p.textContent="هنوز موردی ثبت نشده است.";wrap.append(p);return}const t=document.createElement("table");t.className="data-table";const thead=document.createElement("thead"),tr=document.createElement("tr");head.forEach(v=>{const th=document.createElement("th");th.textContent=v;tr.append(th)});thead.append(tr);t.append(thead);const body=document.createElement("tbody");rows.forEach(row=>{const tr=document.createElement("tr");row.forEach(v=>{const td=document.createElement("td");td.textContent=String(v??"—");tr.append(td)});body.append(tr)});t.append(body);wrap.append(t)}
function parseEngineJSON(value,fallback={}){
 if(value&&typeof value==="object")return value;
 if(typeof value==="string"&&value.trim()){try{return JSON.parse(value)}catch{}}
 return fallback;
}
function renderEngineInbounds(){
 const wrap=$("view");wrap.replaceChildren();
 if(engineError){const p=document.createElement("div");p.className="empty";p.textContent="اتصال به موتور واقعی VPN برقرار نیست: "+engineError+" — سرویس موتور باید نصب و پیکربندی شود.";wrap.append(p);return}
 if(!inbounds.length){const p=document.createElement("div");p.className="empty";p.textContent="هنوز اینباند واقعی روی موتور VPN ساخته نشده است.";wrap.append(p);return}
 const t=document.createElement("table");t.className="data-table";const h=document.createElement("thead"),hr=document.createElement("tr");["شناسه","نام","پروتکل","پورت","وضعیت","عملیات"].forEach(v=>{const th=document.createElement("th");th.textContent=v;hr.append(th)});h.append(hr);t.append(h);
 const b=document.createElement("tbody");
 inbounds.forEach(x=>{
  const tr=document.createElement("tr");[x.id,x.remark,x.protocol,x.port,x.enable?"فعال":"غیرفعال"].forEach(v=>{const td=document.createElement("td");td.textContent=String(v??"—");tr.append(td)});
  const td=document.createElement("td"),edit=document.createElement("button"),del=document.createElement("button");
  edit.className="primary";edit.textContent="ویرایش";edit.addEventListener("click",()=>openInboundEditor(x));
  del.textContent="حذف";del.addEventListener("click",async()=>{if(!confirm("اینباند واقعی حذف شود؟"))return;try{await api("/api/v1/engine/inbounds/"+x.id,{method:"DELETE",body:"{}"});await loadAll();render()}catch(e){alert(e.message)}});
  td.append(edit,del);tr.append(td);
 });
 t.append(b);wrap.append(t);
}
function openInboundEditor(inbound){
 const currentProtocol=inbound.protocol==="l2tp"&&parseEngineJSON(inbound.settings,{}).allowRaw?"l2tp-raw":inbound.protocol==="awg"?"amneziawg":inbound.protocol;
 $("modal-title").textContent="ویرایش اینباند #"+inbound.id+" — "+(inbound.remark||inbound.protocol);
 const opts=protocolList.map(x=>'<option value="'+x[0]+'">'+x[1]+'</option>').join("");
 $("data-form").innerHTML=field("نام اینباند","name")+'<label class="field">پروتکل<select name="protocol">'+opts+'</select></label>'+field("پورت","port","number",true,'min="1" max="65535"')+field("Listen IP","listen","text",false)+'<label class="field check-field"><input name="enabled" type="checkbox"> اینباند فعال باشد</label><label class="field">تنظیمات پروتکل (JSON)<textarea name="settings" rows="7"></textarea></label><label class="field">تنظیمات انتقال / TLS / Reality (JSON)<textarea name="streamSettings" rows="7"></textarea></label><label class="field">تنظیمات Sniffing (JSON)<textarea name="sniffing" rows="4"></textarea></label><button class="primary" type="submit">ذخیره تغییرات</button>';
 const form=$("data-form"),picker=form.elements.protocol;
 picker.value=protocolList.some(x=>x[0]===currentProtocol)?currentProtocol:inbound.protocol;
 picker.disabled=true;
 form.elements.name.value=inbound.remark||"";
 form.elements.port.value=Number(inbound.port)||"";
 form.elements.listen.value=inbound.listen||"";
 form.elements.enabled.checked=inbound.enable!==false;
 form.elements.settings.value=JSON.stringify(parseEngineJSON(inbound.settings,{}),null,2);
 form.elements.streamSettings.value=JSON.stringify(parseEngineJSON(inbound.streamSettings,{}),null,2);
 form.elements.sniffing.value=JSON.stringify(parseEngineJSON(inbound.sniffing,{}),null,2);
 const originalProtocol=picker.value;
 picker.addEventListener("change",()=>{if(picker.value===originalProtocol)return;const d=inboundDefaults(picker.value);form.elements.settings.value=JSON.stringify(d.settings,null,2);form.elements.streamSettings.value=JSON.stringify(d.streamSettings,null,2);form.elements.sniffing.value=JSON.stringify(d.sniffing,null,2)});
 $("modal-error").textContent="تغییر پروتکل درجا مجاز نیست؛ برای تغییر پروتکل، اینباند را حذف و با پروتکل جدید ایجاد کن.";$("modal").classList.remove("hidden");
 form.onsubmit=async e=>{
  e.preventDefault();$("modal-error").textContent="";
  let settings,streamSettings,sniffing;
  try{settings=JSON.parse(form.elements.settings.value||"{}");streamSettings=JSON.parse(form.elements.streamSettings.value||"{}");sniffing=JSON.parse(form.elements.sniffing.value||"{}")}catch{$("modal-error").textContent="یکی از بخش‌های JSON تنظیمات معتبر نیست";return}
  const body={name:form.elements.name.value.trim(),protocol:picker.value,port:Number(form.elements.port.value),listen:form.elements.listen.value.trim(),enabled:form.elements.enabled.checked,settings,streamSettings,sniffing};
  try{await api("/api/v1/engine/inbounds/"+inbound.id,{method:"PATCH",body:JSON.stringify(body)});$("modal").classList.add("hidden");await loadAll();render()}catch(err){$("modal-error").textContent=err.message}
 };
}

function clientIdentityValue(protocol,client){
 const mode=clientMode(protocol);
 if(mode==="password")return String(client.password||"");
 if(mode==="auth")return String(client.auth||"");
 if(mode==="shadowsocks")return String(client.email||"");
 return String(client.id||"");
}
function clientMode(protocol){
 if(["l2tp","pptp","openvpn","openconnect","sstp","ikev2"].includes(protocol))return "userpass";
 if(["trojan","anytls","naive"].includes(protocol))return "password";
 if(["hysteria","hysteria2"].includes(protocol))return "auth";
 if(protocol==="shadowsocks")return "shadowsocks";
 if(protocol==="tuic")return "idpass";
 if(["wireguard","wg-c","amneziawg","gre","mtproto"].includes(protocol))return "email";
 return "id";
}
function randomToken(length=24){
 const bytes=new Uint8Array(length);
 if(globalThis.crypto?.getRandomValues)crypto.getRandomValues(bytes);
 else for(let i=0;i<length;i++)bytes[i]=Math.floor(Math.random()*256);
 return Array.from(bytes,b=>b.toString(16).padStart(2,"0")).join("");
}
function randomUUID(){
 if(globalThis.crypto?.randomUUID)return crypto.randomUUID();
 const b=new Uint8Array(16);
 if(globalThis.crypto?.getRandomValues)crypto.getRandomValues(b);
 else for(let i=0;i<16;i++)b[i]=Math.floor(Math.random()*256);
 b[6]=(b[6]&15)|64;b[8]=(b[8]&63)|128;
 const h=Array.from(b,x=>x.toString(16).padStart(2,"0")).join("");
 return h.slice(0,8)+"-"+h.slice(8,12)+"-"+h.slice(12,16)+"-"+h.slice(16,20)+"-"+h.slice(20);
}
function localDateValue(ms){
 if(!ms)return "";
 const d=new Date(Number(ms));if(Number.isNaN(d.getTime()))return "";
 return new Date(d.getTime()-d.getTimezoneOffset()*60000).toISOString().slice(0,16);
}
function clientEditorMarkup(protocol,client={}){
 const mode=clientMode(protocol);
 let identityLabel=mode==="password"?"رمز اتصال":mode==="auth"?"کلید احراز هویت":"شناسه کاربر";
 let identityName=mode==="password"?"password":mode==="auth"?"auth":"id";
 let html='<div class="form-grid">'+
 '<label class="field">نام کاربر / ایمیل<input name="email" required maxlength="128"></label>';
 if(mode!=="shadowsocks"&&mode!=="email")html+='<label class="field">'+identityLabel+'<input name="'+identityName+'" required autocomplete="off"></label>';
 if(mode==="userpass"||mode==="idpass"||mode==="shadowsocks"||protocol==="ssh")html+='<label class="field">رمز عبور<input name="password" required autocomplete="new-password"></label>';
 if(mode==="shadowsocks")html+='<label class="field">روش رمزنگاری<select name="method"><option value="chacha20-ietf-poly1305">chacha20-ietf-poly1305</option><option value="aes-128-gcm">aes-128-gcm</option><option value="aes-256-gcm">aes-256-gcm</option></select></label>';
 html+='<label class="field check-field"><input name="enable" type="checkbox" checked> حساب فعال باشد</label>'+'<label class="field">سهمیه (GB؛ صفر = نامحدود)<input name="quotaGB" type="number" min="0" step="0.1"></label>'+
 '<label class="field">تاریخ انقضا<input name="expiresAt" type="datetime-local"></label>'+
 '<label class="field">محدودیت IP<input name="limitIp" type="number" min="0" step="1"></label>'+
 '<label class="field">توضیحات<input name="comment" maxlength="200"></label>'+
 '</div><button class="primary" type="submit">ذخیره کاربر</button>';
 return html;
}
function fillClientEditor(form,protocol,client={}){
 const mode=clientMode(protocol);
 const set=(name,value)=>{const el=form.elements.namedItem(name);if(el)el.value=value??""};
 set("email",client.email||client.id||"");
 const enabled=form.elements.namedItem("enable");if(enabled)enabled.checked=client.enable!==false;
 if(mode==="password")set("password",client.password||"");
 else if(mode==="auth")set("auth",client.auth||"");
 else if(mode==="email")set("id",client.email||"");
 else if(mode!=="shadowsocks")set("id",client.id||"");
 if(mode==="userpass"||mode==="idpass"||mode==="shadowsocks"||protocol==="ssh")set("password",client.password||"");
 if(mode==="shadowsocks")set("method",client.method||"chacha20-ietf-poly1305");
 set("quotaGB",client.totalGB?Number(client.totalGB)/1073741824:0);
 set("expiresAt",localDateValue(client.expiryTime));
 set("limitIp",client.limitIp||0);
 set("comment",client.comment||"");
}
function readClientEditor(form,protocol,original={}){
 const mode=clientMode(protocol),data=new FormData(form),client={...original};
 const value=name=>String(data.get(name)||"").trim();
 client.email=value("email");
 client.enable=!!form.elements.namedItem("enable")?.checked;
 const quota=Math.max(0,Number(value("quotaGB"))||0);
 client.totalGB=Math.round(quota*1073741824);
 const expiry=value("expiresAt");
 client.expiryTime=expiry?new Date(expiry).getTime():0;
 client.limitIp=Math.max(0,parseInt(value("limitIp")||"0",10)||0);
 client.comment=value("comment");
 if(mode==="password")client.password=value("password");
 else if(mode==="auth")client.auth=value("auth");
 else if(mode==="email")client.id=client.email;
 else if(mode==="shadowsocks"){client.method=value("method");client.password=value("password");}
 else client.id=value("id");
 if(mode==="userpass"||mode==="idpass"||protocol==="ssh")client.password=value("password");
 return client;
}
function openClientEditor({inboundId,protocol,identity,raw,email}){
 const existing=raw||{},isEdit=!!inboundId&&!!identity;
 $("modal-error").textContent="";
 $("modal-title").textContent=(isEdit?"ویرایش کاربر — ":"افزودن کاربر — ")+(email||identity||"");
 $("data-form").innerHTML=clientEditorMarkup(protocol,existing)+'<p class="muted">اطلاعات پروتکل به‌صورت خودکار با موتور VPN هماهنگ می‌شود.</p>';
 fillClientEditor($("data-form"),protocol,existing);
 if(role==="reseller"&&isEdit&&resellerInfo){
  const quotaField=$("data-form").elements.quotaGB;if(quotaField)quotaField.min="0";
  if(Number(resellerInfo.daysPerGb)>0){const expiry=$("data-form").elements.expiresAt?.closest("label");if(expiry)expiry.hidden=true;const note=document.createElement("p");note.className="muted";note.textContent="مدت باقیمانده بر اساس تغییر سهمیه و قانون "+resellerInfo.daysPerGb+" روز به‌ازای هر GB محاسبه می‌شود؛ تاریخ انقضا قابل ویرایش نیست.";const grid=$("data-form").querySelector(".form-grid");if(grid)grid.after(note)}
  else{const note=document.createElement("p");note.className="muted";note.textContent="حداقل افزایش سهمیه در هر ویرایش: "+(resellerInfo.minAddGb||0)+" GB. کسر سهمیه فقط تا میزان ترافیک مصرف‌نشده قابل بازگشت است.";const grid=$("data-form").querySelector(".form-grid");if(grid)grid.after(note)}
 }
 if(!isEdit){
  const mode=clientMode(protocol);
  if(mode==="password")$("data-form").elements.password.value=randomToken(24);
  else if(mode==="auth")$("data-form").elements.auth.value=randomToken(24);
  else if(mode==="userpass"||protocol==="ssh")$("data-form").elements.password.value=randomToken(16);
  else if(mode==="idpass"){$("data-form").elements.id.value=randomUUID();$("data-form").elements.password.value=randomToken(24)}
  if(mode==="shadowsocks")$("data-form").elements.password.value=randomToken(24);
  if(mode==="id")$("data-form").elements.id.value=["vless","vmess","wireguard","tuic"].includes(protocol)?randomUUID():"user-"+randomToken(5);
  if(mode==="userpass")$("data-form").elements.id.value="user-"+randomToken(5);
 }
 $("modal").classList.remove("hidden");
 $("data-form").onsubmit=async e=>{
  e.preventDefault();$("modal-error").textContent="";
  const client=readClientEditor(e.target,protocol,existing);
  if(!client.email){$("modal-error").textContent="نام کاربر الزامی است";return}
  if(clientIdentityValue(protocol,client).includes("/")){$("modal-error").textContent="شناسه اتصال نباید شامل / باشد";return}
  if((clientMode(protocol)==="userpass"||protocol==="ssh")&&!client.password){$("modal-error").textContent="رمز عبور الزامی است";return}
  try{
   const url=isEdit?(role==="reseller"?"/api/v1/reseller/clients/":"/api/v1/engine/clients/")+inboundId+"/"+encodeURIComponent(identity):(role==="reseller"?"/api/v1/reseller/clients":"/api/v1/engine/clients");
   const body=isEdit?{settings:{clients:[client]}}:{inboundId:Number(inboundId),settings:{clients:[client]}};
   await api(url,{method:isEdit?"PATCH":"POST",body:JSON.stringify(body)});
   $("modal").classList.add("hidden");if(role==="reseller"){await loadResellerView();page="reseller";render()}else{await loadAll();render()}
  }catch(err){$("modal-error").textContent=err.message}
 };
}
function editEngineClient(x){openClientEditor(x)}
function connectionConfig(x){
 const inbound=inbounds.find(v=>Number(v.id)===Number(x.inboundId));if(!inbound)return "";
 const pageHost=String(window.location.hostname||"").trim();
 const metricHost=String(systemMetrics?.location?.publicIP||systemMetrics?.location?.publicIp||systemMetrics?.location?.ip||"").trim();
 const isLoopback=h=>!h||h==="localhost"||h==="0.0.0.0"||h==="::1"||h==="127.0.0.1";
 const host=!isLoopback(pageHost)?pageHost:(!isLoopback(metricHost)?metricHost:"");
 if(!host)return "";
 const port=Number(inbound.port),protocol=String(x.protocol||"").toLowerCase(),email=String(x.email||x.username||"user");
 const stream=parseEngineJSON(inbound.streamSettings,{}),network=stream.network||"tcp",security=stream.security||"none";
 const params=new URLSearchParams();params.set("type",network);
 let sni="",path="",service="",fp="chrome";
 if(security==="tls"){const tls=stream.tlsSettings||{};sni=tls.serverName||host;fp=tls.fingerprint||"chrome";if(tls.alpn)params.set("alpn",Array.isArray(tls.alpn)?tls.alpn.join(","):tls.alpn)}
 if(security==="reality"){const r=stream.realitySettings||{};sni=r.serverName||host;fp=r.fingerprint||"chrome";if(r.publicKey||r.settings?.publicKey)params.set("pbk",r.publicKey||r.settings.publicKey);if(r.shortId)params.set("sid",r.shortId);if(r.spiderX)params.set("spx",r.spiderX)}
 if(network==="ws"){const ws=stream.wsSettings||{};path=ws.path||"/";if(ws.headers?.Host)params.set("host",ws.headers.Host)}
 if(network==="grpc"){service=stream.grpcSettings?.serviceName||"";if(service)params.set("serviceName",service)}
 if(security!=="none"&&sni)params.set("sni",sni);if(security!=="none")params.set("fp",fp);if(security!=="none")params.set("security",security);
 if(path)params.set("path",path);
 const id=String(x.identity||"");
 if(protocol==="vless")return "vless://"+encodeURIComponent(id)+"@"+host+":"+port+"?"+params.toString()+"#"+encodeURIComponent(email);
 if(protocol==="trojan")return "trojan://"+encodeURIComponent(id)+"@"+host+":"+port+"?"+params.toString()+"#"+encodeURIComponent(email);
 if(protocol==="vmess"){
  const cfg={v:"2",ps:email,add:host,port:String(port),id,aid:"0",scy:"auto",net:network,type:"none",host:"",path:"",tls:security==="tls"?"tls":""};
  if(network==="ws"){cfg.host=stream.wsSettings?.headers?.Host||"";cfg.path=stream.wsSettings?.path||"/"}
  if(security==="tls")cfg.sni=sni;
  return "vmess://"+btoa(unescape(encodeURIComponent(JSON.stringify(cfg))));
 }
 if(protocol==="shadowsocks"){
  const settings=parseEngineJSON(inbound.settings,{}),method=x.raw?.method||settings.method||"chacha20-ietf-poly1305",password=x.raw?.password||id;
  return "ss://"+btoa(unescape(encodeURIComponent(method+":"+password)))+"@"+host+":"+port+"?"+params.toString()+"#"+encodeURIComponent(email);
 }
 if(protocol==="anytls"){
  const password=x.raw?.password||id;if(!password)return "";
  const sni=stream.tlsSettings?.serverName||stream.realitySettings?.serverName||host;
  const q=new URLSearchParams({security:"tls",sni});return "anytls://"+encodeURIComponent(password)+"@"+host+":"+port+"?"+q.toString()+"#"+encodeURIComponent(email);
 }
 if(protocol==="hysteria"||protocol==="hysteria2"){
  const settings=parseEngineJSON(inbound.settings,{}),password=x.raw?.password||id;if(!password)return "";
  const q=new URLSearchParams();const sni=stream.tlsSettings?.serverName||stream.realitySettings?.serverName||host;
  if(sni)q.set("sni",sni);q.set("insecure","0");
  if(settings.obfs)q.set("obfs",settings.obfs);if(settings.obfsPassword)q.set("obfs-password",settings.obfsPassword);
  return "hysteria2://"+encodeURIComponent(password)+"@"+host+":"+port+"/?"+q.toString()+"#"+encodeURIComponent(email);
 }
 if(protocol==="tuic"){
  const uuid=x.raw?.uuid||id,password=x.raw?.password||id;if(!uuid||!password)return "";
  const settings=parseEngineJSON(inbound.settings,{}),q=new URLSearchParams({congestion_control:settings.congestionControl||"cubic",udp_relay_mode:"native",alpn:"h3"});
  const sni=stream.tlsSettings?.serverName||host;if(sni)q.set("sni",sni);
  return "tuic://"+encodeURIComponent(uuid)+":"+encodeURIComponent(password)+"@"+host+":"+port+"?"+q.toString()+"#"+encodeURIComponent(email);
 }
 return "";
}
function renderEngineClients(){
 const wrap=$("view");wrap.replaceChildren();
 if(clientError){const p=document.createElement("div");p.className="empty";p.textContent="دریافت کاربران از موتور VPN ممکن نیست: "+clientError;wrap.append(p);return}
 if(!clients.length){const p=document.createElement("div");p.className="empty";p.textContent="هنوز کاربری روی اینباندهای موتور VPN ثبت نشده است.";wrap.append(p);return}
 const t=document.createElement("table");t.className="data-table";
 const h=document.createElement("thead"),hr=document.createElement("tr");
 ["نام کاربر","اینباند","پروتکل","شناسه اتصال","وضعیت اتصال","آخرین اتصال","سرعت لحظه‌ای","حجم مصرفی","عملیات"].forEach(v=>{const th=document.createElement("th");th.textContent=v;hr.append(th)});h.append(hr);t.append(h);
 const b=document.createElement("tbody");
 clients.forEach(x=>{
  const tr=document.createElement("tr");
  const used=Number(x.up||0)+Number(x.down||0);
  const lastSeen=Number(x.lastOnline)>0?new Date(Number(x.lastOnline)*1000).toLocaleString("fa-IR"):"—";
  [x.email||x.username||"—",x.inboundName||("#"+x.inboundId),x.protocol,x.identity,x.enable===false?"غیرفعال":x.online===true?"آنلاین":x.online===false?"آفلاین":"نامشخص",lastSeen,(()=>{const s=liveSpeeds.get(String(x.inboundId)+":"+String(x.identity));return s?"↑ "+formatRate(s.up)+"  ↓ "+formatRate(s.down):"در حال نمونه‌گیری"})(),(used/1073741824).toFixed(2)+" GB"].forEach(v=>{const td=document.createElement("td");td.textContent=String(v??"—");tr.append(td)});
  const td=document.createElement("td"),share=document.createElement("button"),edit=document.createElement("button"),del=document.createElement("button");
  share.textContent="کد اتصال / QR";share.addEventListener("click",()=>{const cfg=connectionConfig(x);if(!cfg){alert("برای این پروتکل یا تنظیمات فعلی، لینک استاندارد قابل تولید نیست. تنظیمات TLS/Reality و شناسه را بررسی کنید.");return}showConnectionDialog(cfg,x.email||x.username||"کاربر")});
  const sub=document.createElement("button");sub.textContent="ساخت اشتراک";sub.addEventListener("click",()=>createSubscription(x));
  edit.className="primary";edit.textContent="ویرایش";edit.addEventListener("click",()=>editEngineClient(x));
  del.textContent="حذف";del.addEventListener("click",async()=>{if(!confirm("کاربر "+(x.email||x.identity)+" از اینباند حذف شود؟"))return;try{await api("/api/v1/engine/clients/"+x.inboundId+"/"+encodeURIComponent(x.identity),{method:"DELETE",body:"{}"});await loadAll();render()}catch(e){alert(e.message)}});
  td.append(share,sub,edit,del);tr.append(td);b.append(tr);
 });
 t.append(b);wrap.append(t);
}
async function copyText(text){
 try{if(navigator.clipboard&&window.isSecureContext){await navigator.clipboard.writeText(text);return true}}catch{}
 const area=document.createElement("textarea");area.value=text;area.style.position="fixed";area.style.opacity="0";document.body.append(area);area.select();let ok=false;try{ok=document.execCommand("copy")}catch{}area.remove();return ok;
}
function showConnectionDialog(config,label){
 $("modal-title").textContent="کد اتصال · "+label;
 $("data-form").innerHTML='<div class="share-dialog"><div id="connection-qr" class="qr-box"></div><label class="field">لینک اتصال<textarea id="connection-value" rows="4" readonly></textarea></label><div class="share-actions"><button type="button" class="primary" id="copy-connection">کپی لینک</button><button type="button" id="close-share">بستن</button></div><p class="muted">QR به‌صورت محلی در مرورگر ساخته می‌شود؛ لینک اتصال به سرویس ثالث ارسال نمی‌شود.</p></div>';
 $("data-form").onsubmit=e=>e.preventDefault();$("connection-value").value=config;$("modal").classList.remove("hidden");
 if(typeof QRCode==="function")new QRCode($("connection-qr"),{text:config,width:220,height:220,colorDark:"#061126",colorLight:"#ffffff",correctLevel:QRCode.CorrectLevel.M});
 else $("connection-qr").textContent="کتابخانه QR بارگذاری نشد";
 $("copy-connection").onclick=async()=>{const ok=await copyText(config);$("copy-connection").textContent=ok?"کپی شد":"کپی نشد؛ متن را دستی انتخاب کنید"};
 $("close-share").onclick=()=>$("modal").classList.add("hidden");
}
async function createSubscription(x){
 const config=connectionConfig(x);if(!config){alert("برای این کاربر لینک قابل اشتراک‌سازی تولید نشد؛ ابتدا تنظیمات پروتکل را بررسی کنید.");return}
 const name=String(x.email||x.username||"AMIN VPN user");
 try{
  const content=btoa(unescape(encodeURIComponent(config)));
  const result=await api(role==="reseller"?"/api/v1/reseller/subscriptions":"/api/v1/subscriptions",{method:"POST",body:JSON.stringify({name,content,inboundId:Number(x.inboundId),identity:String(x.identity||"")})});
  if(role==="reseller")await loadResellerView();
  const url=window.location.origin+"/sub/"+result.token,pageUrl=window.location.origin+"/subscription/"+result.token;
  $("modal-title").textContent="اشتراک ساخته شد · "+name;
  $("data-form").innerHTML='<div class="share-dialog"><div id="subscription-qr" class="qr-box"></div><label class="field">آدرس اشتراک<textarea id="subscription-value" rows="3" readonly></textarea></label><div class="share-actions"><button type="button" class="primary" id="copy-subscription">کپی آدرس</button><a id="open-subscription-page" class="secondary" target="_blank" rel="noopener">صفحه وضعیت و QR</a><button type="button" id="close-subscription">بستن</button></div><p class="muted">این آدرس فقط تنظیمات همین کاربر را منتشر می‌کند. آن را محرمانه نگه دارید.</p></div>';
  $("data-form").onsubmit=e=>e.preventDefault();$("subscription-value").value=url;$("open-subscription-page").href=pageUrl;$("modal").classList.remove("hidden");
  if(typeof QRCode==="function")new QRCode($("subscription-qr"),{text:url,width:220,height:220,colorDark:"#061126",colorLight:"#ffffff",correctLevel:QRCode.CorrectLevel.M});
  $("copy-subscription").onclick=async()=>{const ok=await copyText(url);$("copy-subscription").textContent=ok?"کپی شد":"کپی نشد؛ آدرس را دستی انتخاب کنید"};
  $("close-subscription").onclick=()=>{$("modal").classList.add("hidden");if(role==="reseller")render();else if(page==="subscriptions")void renderSubscriptions()};
 }catch(e){alert("ساخت اشتراک ناموفق بود: "+e.message)}
}
async function renderSubscriptions(){
 const wrap=$("view");wrap.replaceChildren();wrap.classList.add("subscriptions-view");
 let list=[];
 try{list=await api("/api/v1/subscriptions");subscriptions=Array.isArray(list)?list:[]}catch(e){
  const p=document.createElement("div");p.className="empty subscription-empty";p.textContent="دریافت اشتراک‌ها ناموفق بود: "+e.message;wrap.append(p);return
 }
 const head=document.createElement("section");head.className="subscription-hero";
 const intro=document.createElement("div");intro.className="subscription-intro";
 const eyebrow=document.createElement("small");eyebrow.textContent="AMIN SECURE ACCESS";
 const title=document.createElement("h2");title.textContent="مرکز اشتراک‌های امن";
 const desc=document.createElement("p");desc.textContent="لینک‌های اتصال کاربران را مدیریت، کپی و به‌صورت QR به اشتراک بگذارید.";
 intro.append(eyebrow,title,desc);
 const count=document.createElement("div");count.className="subscription-total";
 const num=document.createElement("strong");num.textContent=String(subscriptions.length).replace(/\\d/g,d=>"۰۱۲۳۴۵۶۷۸۹"[Number(d)]);
 const cap=document.createElement("span");cap.textContent="اشتراک فعال";
 count.append(num,cap);head.append(intro,count);wrap.append(head);
 const tools=document.createElement("div");tools.className="subscription-toolbar";
 const label=document.createElement("div");label.innerHTML="<b>اشتراک‌های شما</b><small>مدیریت دسترسی و لینک‌های اتصال</small>";
 const refresh=document.createElement("button");refresh.className="secondary";refresh.textContent="↻ تازه‌سازی";refresh.onclick=()=>renderSubscriptions();
 tools.append(label,refresh);wrap.append(tools);
 const source=document.createElement("section");source.className="subscription-source";
 const sourceHead=document.createElement("div");sourceHead.className="subscription-source-head";
 const sourceTitle=document.createElement("h3");sourceTitle.textContent="ساخت اشتراک از کاربران واقعی";
 const sourceNote=document.createElement("p");sourceNote.textContent="برای هر کاربر ثبت‌شده در موتور VPN می‌توانی لینک اتصال و QR اختصاصی بسازی.";
 sourceHead.append(sourceTitle,sourceNote);source.append(sourceHead);
 if(clientError){const warning=document.createElement("p");warning.className="empty";warning.textContent="فهرست کاربران موتور در دسترس نیست: "+clientError;source.append(warning)}
 else if(!clients.length){const emptyUsers=document.createElement("p");emptyUsers.className="empty";emptyUsers.textContent="هنوز کاربری در اینباندهای واقعی موتور وجود ندارد. ابتدا اینباند بساز و سپس از بخش کاربران، حساب VPN ایجاد کن.";source.append(emptyUsers)}
 else{
  const userGrid=document.createElement("div");userGrid.className="subscription-user-grid";
  clients.forEach(x=>{
   const item=document.createElement("article");item.className="subscription-user";
   const identity=document.createElement("div");identity.className="subscription-user-meta";
   const username=document.createElement("b");username.textContent=x.email||x.username||x.identity||"کاربر بدون نام";
   const details=document.createElement("small");details.textContent=(x.inboundName||("Inbound #"+x.inboundId))+" · "+String(x.protocol||"").toUpperCase();
   identity.append(username,details);
   const action=document.createElement("button");action.className="primary";action.textContent="ساخت لینک اشتراک";
   action.disabled=!connectionConfig(x);action.title=action.disabled?"تنظیمات این کاربر برای تولید لینک استاندارد کافی نیست":"ساخت اشتراک اختصاصی";
   action.addEventListener("click",()=>createSubscription(x));
   item.append(identity,action);userGrid.append(item)
  });
  source.append(userGrid)
 }
 wrap.append(source);
 if(!subscriptions.length){const empty=document.createElement("div");empty.className="empty subscription-empty";empty.textContent="هنوز لینک اشتراکی ساخته نشده است. از فهرست کاربران بالا یک اشتراک بساز.";wrap.append(empty);return}
 const grid=document.createElement("div");grid.className="subscription-grid";
 subscriptions.forEach(sub=>{
  const url=window.location.origin+"/sub/"+encodeURIComponent(sub.token),pageUrl=window.location.origin+"/subscription/"+encodeURIComponent(sub.token);
  const card=document.createElement("article");card.className="subscription-card";
  const top=document.createElement("div");top.className="subscription-card-top";
  const icon=document.createElement("span");icon.className="subscription-icon";icon.textContent="▣";
  const meta=document.createElement("div");meta.className="subscription-meta";
  const name=document.createElement("h3");name.textContent=sub.name||"اشتراک بدون نام";
  const date=document.createElement("small");date.textContent="ایجاد شده · "+(sub.createdAt?new Date(sub.createdAt).toLocaleString("fa-IR"):"—");
  const liveInfo=document.createElement("small");const expiry=Number(sub.expiryTime)>0?" · پایان "+new Date(Number(sub.expiryTime)).toLocaleDateString("fa-IR"):"";const usage=Number(sub.usedBytes)>=0&&Number(sub.totalGB)>0?" · مصرف "+fmtBytes(sub.usedBytes)+" از "+fmtBytes(sub.totalGB):Number(sub.usedBytes)>0?" · مصرف "+fmtBytes(sub.usedBytes):"";liveInfo.textContent=(usage+expiry)||"وضعیت از موتور VPN دریافت می‌شود";
  meta.append(name,date,liveInfo);const status=document.createElement("span");status.className="subscription-status";const statusLabels={active:"فعال",expired:"منقضی",disabled:"غیرفعال",missing:"کاربر حذف‌شده",unavailable:"موتور در دسترس نیست",legacy:"اشتراک قدیمی"};status.textContent=statusLabels[sub.status]||"نامشخص";if(sub.status!=="active"&&sub.status!=="legacy")status.classList.add("is-inactive");
  top.append(icon,meta,status);
  const linkbox=document.createElement("div");linkbox.className="subscription-link";
  const linklabel=document.createElement("small");linklabel.textContent="آدرس اختصاصی اشتراک";
  const link=document.createElement("code");link.textContent=url;link.dir="ltr";
  linkbox.append(linklabel,link);
  const actions=document.createElement("div");actions.className="subscription-actions";
  const copy=document.createElement("button");copy.className="primary";copy.textContent="کپی لینک";copy.onclick=async()=>{const ok=await copyText(url);copy.textContent=ok?"✓ کپی شد":"کپی ناموفق";setTimeout(()=>copy.textContent="کپی لینک",1600)};
  const qr=document.createElement("button");qr.className="secondary";qr.textContent="نمایش QR";qr.onclick=()=>showConnectionDialog(url,"آدرس اشتراک "+(sub.name||""));
  const del=document.createElement("button");del.className="danger";del.textContent="لغو دسترسی";del.onclick=async()=>{if(!confirm("این آدرس اشتراک باطل شود؟"))return;del.disabled=true;try{await api("/api/v1/subscriptions/"+encodeURIComponent(sub.token),{method:"DELETE",body:"{}"});await renderSubscriptions()}catch(e){alert(e.message);del.disabled=false}};
  const pageLink=document.createElement("a");pageLink.href=pageUrl;pageLink.target="_blank";pageLink.rel="noopener";pageLink.className="secondary";pageLink.textContent="صفحه وضعیت و QR";actions.append(copy,qr,pageLink,del);card.append(top,linkbox,actions);grid.append(card)
 });
 wrap.append(grid)
}
function renderProtocols(){
 const root=$("protocol-grid");root.replaceChildren();
 const xray=new Set(["vless","vmess","trojan","shadowsocks","anytls","tuic","hysteria","hysteria2","naive","wireguard"]);
 const integrated=new Set(["l2tp","l2tp-raw","openvpn","openconnect","pptp","sstp","ikev2","wg-c","amneziawg","gre","mtproto","ssh"]);
 const groups=[
  {title:"Xray Core · پروتکل‌های مبتنی بر هسته",note:"این پروتکل‌ها از مسیر API موتور Xray ساخته و مدیریت می‌شوند. اتصال واقعی هر ترکیب انتقال و امنیت باید روی سرور آزموده شود.",items:protocolList.filter(([id])=>xray.has(id)),state:"مسیر ایجاد در API موجود · اتصال واقعی هنوز باید آزموده شود"},
  {title:"سرویس‌های VPN و تونل یکپارچه AminUI",note:"کد موتور مرجع برای این سرویس‌ها شامل چرخه اینباند و مدیریت حساب است؛ وضعیت نصب daemon، فایروال و اتصال واقعی باید در سرور تأیید شود.",items:protocolList.filter(([id])=>integrated.has(id)),state:"سرویس در کد موتور موجود · نصب daemon و اتصال واقعی باید آزموده شود"},
  {title:"پروتکل‌های نیازمند بررسی جداگانه",note:"تا زمان تأیید مسیر اجرایی و چرخه ساخت/حذف، این موارد به‌عنوان قابلیت فعال معرفی نمی‌شوند.",items:protocolList.filter(([id])=>!xray.has(id)&&!integrated.has(id)),state:"نیازمند تأیید پیاده‌سازی"}
 ];
 groups.forEach((group,index)=>{
  const section=document.createElement("section");section.className="protocol-group";
  const head=document.createElement("div");head.className="protocol-group-head";
  const title=document.createElement("h3");title.textContent=group.title;
  const note=document.createElement("p");note.textContent=group.note;head.append(title,note);section.append(head);
  const grid=document.createElement("div");grid.className="protocol-cards";
  group.items.forEach(([id,name])=>{
   const card=document.createElement("article");card.className="protocol protocol-detail "+(index===0?"protocol-xray":"protocol-pending");
   const icon=document.createElement("span");icon.className="protocol-symbol";icon.textContent=name.slice(0,2).toUpperCase();
   const label=document.createElement("b");label.textContent=name;
   const state=document.createElement("small");state.className="protocol-state";state.textContent=group.state;
   const code=document.createElement("code");code.textContent=id.toUpperCase();
   const activeCount=inbounds.filter(v=>String(v.protocol||"").toLowerCase()===id||(id==="hysteria2"&&String(v.protocol||"").toLowerCase()==="hysteria")).length;
   const count=document.createElement("small");count.className="protocol-count";count.textContent=activeCount+" اینباند ثبت‌شده";
   card.append(icon,label,state,code,count);
   if(xray.has(id)||integrated.has(id)){const create=document.createElement("button");create.type="button";create.className="secondary";create.textContent="＋ ایجاد اینباند";create.onclick=()=>{openForm("inbounds");const form=$("data-form"),select=form&&form.elements.protocol;if(select){select.value=id;select.dispatchEvent(new Event("change"))}};card.append(create)}
   grid.append(card)
  });
  section.append(grid);root.append(section)
 })
}
document.querySelectorAll(".nav").forEach(b=>b.addEventListener("click",()=>{page=b.dataset.page;activeNode=null;render()}));
$("add-action").addEventListener("click",()=>openForm(page));
function field(label,name,type="text",required=true,extra=""){return '<label class="field">'+label+'<input name="'+name+'" type="'+type+'" '+(required?"required":"")+' '+extra+'></label>'}
function inboundDefaults(protocol){
 const emptyStream={};
 const sniffing={enabled:false,destOverride:["http","tls","quic","fakedns"],metadataOnly:false,routeOnly:false};
 switch(protocol){
  case "vless":return {settings:{clients:[],decryption:"none",encryption:"none",fallbacks:[],flow:""},streamSettings:emptyStream,sniffing};
  case "vmess":return {settings:{clients:[]},streamSettings:emptyStream,sniffing};
  case "trojan":return {settings:{clients:[],fallbacks:[]},streamSettings:emptyStream,sniffing};
  case "shadowsocks":return {settings:{method:"chacha20-ietf-poly1305",password:randomToken(16),network:"tcp,udp",clients:[],ivCheck:false},streamSettings:emptyStream,sniffing};
  case "anytls":return {settings:{clients:[],paddingScheme:["stop=8","0=30-30","1=100-400","2=400-500,c,500-1000,c,500-1000,c,500-1000,c,500-1000","3=9-9,500-1000","4=500-1000","5=500-1000","6=500-1000","7=500-1000"]},streamSettings:emptyStream,sniffing};
  case "tuic":return {settings:{clients:[],congestionControl:"cubic",authTimeout:3,zeroRttHandshake:false,heartbeat:10,udpTimeout:60},streamSettings:emptyStream,sniffing};
  case "hysteria":return {settings:{version:1,clients:[]},streamSettings:emptyStream,sniffing};
  case "hysteria2":return {settings:{version:2,clients:[]},streamSettings:emptyStream,sniffing};
  case "l2tp":return {settings:{ipsecEnable:true,ipsecPsk:randomToken(24),allowRaw:false,clientToClient:false,crossInbound:false,ipRanges:[],dns1:"8.8.8.8",dns2:"8.8.4.4",mtu:1400,userLimit:10,userLimitStrategy:"accept",clients:[],externalProxy:[]},streamSettings:{},sniffing:{}};
  case "l2tp-raw":return {settings:{ipsecEnable:false,ipsecPsk:"",allowRaw:true,clientToClient:false,crossInbound:false,ipRanges:[],dns1:"8.8.8.8",dns2:"8.8.4.4",mtu:1400,userLimit:10,userLimitStrategy:"accept",clients:[],externalProxy:[]},streamSettings:{},sniffing:{}};
  case "pptp":return {settings:{clientToClient:false,crossInbound:false,ipRanges:[],dns1:"8.8.8.8",dns2:"8.8.4.4",mtu:1400,userLimit:10,userLimitStrategy:"accept",clients:[],externalProxy:[]},streamSettings:{},sniffing:{}};
  case "openconnect":return {settings:{dns1:"8.8.8.8",dns2:"8.8.4.4",mtu:1420,tlsUseFile:false,certificateFile:"",keyFile:"",certificate:"",key:"",caCert:"",clients:[],externalProxy:[],clientToClient:false,crossInbound:false,ipRanges:[],userLimit:10,userLimitStrategy:"accept"},streamSettings:{},sniffing:{}};
  case "sstp":return {settings:{dns1:"8.8.8.8",dns2:"8.8.4.4",mtu:1400,tlsUseFile:false,certificateFile:"",keyFile:"",certificate:"",key:"",caCert:"",clients:[],externalProxy:[],clientToClient:false,crossInbound:false,ipRanges:[],userLimit:10,userLimitStrategy:"accept"},streamSettings:{},sniffing:{}};
  case "ikev2":return {settings:{dns1:"8.8.8.8",dns2:"8.8.4.4",mtu:1400,authMode:"eap-mschapv2",psk:"",serverAddr:"",nattPort:4500,tlsUseFile:false,certificateFile:"",keyFile:"",certificate:"",key:"",caCert:"",clients:[],externalProxy:[],clientToClient:false,crossInbound:false,ipRanges:[],userLimit:10,userLimitStrategy:"accept"},streamSettings:{},sniffing:{}};
  case "wg-c":return {settings:{dns1:"1.1.1.1",dns2:"1.0.0.1",mtu:1420,serverPrivKey:"",serverPubKey:"",pskEnable:false,clients:[],clientToClient:false,crossInbound:false,ipRanges:[],userLimit:10,userLimitStrategy:"accept",externalProxy:[]},streamSettings:{},sniffing:{}};
  case "amneziawg":return {settings:{dns1:"1.1.1.1",dns2:"1.0.0.1",mtu:1420,jc:4,jmin:8,jmax:80,s1:77,s2:90,h1:"",h2:"",h3:"",h4:"",serverPrivKey:"",serverPubKey:"",pskEnable:false,clients:[],clientToClient:false,crossInbound:false,ipRanges:[],userLimit:10,userLimitStrategy:"accept",externalProxy:[]},streamSettings:{},sniffing:{}};
  case "gre":return {settings:{mtu:0,ttl:64,ipsecEnable:false,ipsecPsk:randomToken(24),allowRaw:true,fouEnable:false,fouPort:15547,clients:[],clientToClient:false,crossInbound:false,ipRanges:[],userLimit:10,userLimitStrategy:"accept"},streamSettings:{},sniffing:{}};
  case "mtproto":return {settings:{modeClassic:true,modeSecure:true,modeTls:true,tlsDomain:"www.google.com",userLimit:10,clients:[],externalProxy:[]},streamSettings:{},sniffing:{}};
  case "ssh":return {settings:{userLimit:10,userLimitStrategy:"accept",externalProxy:[],clients:[],hostKey:""},streamSettings:{},sniffing:{}};
  case "wireguard":return {settings:{mtu:1420,secretKey:"",peers:[],noKernelTun:false,clients:[],clientNetwork:"10.10.0.0/24",userLimit:10},streamSettings:{},sniffing:{}};
  case "openvpn":return {settings:{udpEnable:true,tcpEnable:true,tcpPort:1194,separatePorts:false,tlsUseFile:false,caCertFile:"",serverCertFile:"",serverKeyFile:"",tlsCryptFile:"",tlsCryptEnable:true,friendlyName:"",dns1:"8.8.8.8",dns2:"8.8.4.4",mtu:1500,caCert:"",caKey:"",serverCert:"",serverKey:"",tlsCrypt:"",clients:[],externalProxy:[],cipherMode:"new",ciphers:["AES-256-GCM","AES-128-GCM","CHACHA20-POLY1305"],clientToClient:false,crossInbound:false,ipRanges:[],userLimit:10,userLimitStrategy:"accept"},streamSettings:{},sniffing:{}};
  default:return {settings:{},streamSettings:emptyStream,sniffing};
 }
}
function inboundProtocolFields(protocol){
 const base='<div class="inbound-section"><h4>هویت و پورت</h4>'+field("نام اینباند","name")+'<label class="field">پروتکل<select name="protocol">'+protocolList.map(x=>'<option value="'+x[0]+'">'+x[1]+'</option>').join("")+'</select></label>'+field("پورت اصلی","port","number",true,'min="1" max="65535"')+field("Listen IP (خالی = همه آدرس‌ها)","listen","text",false)+'</div>';
 if(protocol==="l2tp")return base+'<div class="inbound-section"><h4>تنظیمات L2TP / IPsec</h4><label class="field check-field"><input name="ipsecEnable" type="checkbox" checked> فعال‌سازی IPsec (پیشنهادی)</label><p class="muted">برای این اینباند یک PSK مستقل تعیین کن. اگر چند اینباند روی یک Listen IP باشند، موتور به‌دلیل محدودیت IKEv1 نمی‌تواند کلیدهای متفاوت را از هم تشخیص دهد؛ در آن حالت باید کلید مشترک استفاده شود.</p><label class="field">کلید محرمانه IPsec (PSK)<input name="ipsecPsk" type="text" required minlength="16" autocomplete="off" spellcheck="false"></label><button class="secondary" type="button" id="regenerate-ipsec-psk">تولید کلید تصادفی جدید</button><label class="field check-field"><input name="allowRaw" type="checkbox"> اجازه L2TP خام بدون IPsec (ناامن)</label>'+field("محدوده IP کاربران (هر خط یک Range یا CIDR)","ipRanges","text",false,'placeholder="خالی = تخصیص خودکار"')+field("DNS 1","dns1","text",false,'value="8.8.8.8"')+field("DNS 2","dns2","text",false,'value="8.8.4.4"')+field("MTU","mtu","number",true,'value="1400" min="1000" max="1500"')+field("حداکثر دستگاه همزمان هر کاربر (۰ = بدون سقف)","userLimit","number",true,'value="10" min="0" max="64"')+'</div><p class="muted">L2TP/IPsec به UDP 500، 4500 و 1701 و تنظیم درست فایروال/NAT نیاز دارد. PSK باید با حساب‌های کاربران و سرویس IPsec هماهنگ باشد.</p>';
 if(protocol==="openvpn")return base+'<div class="inbound-section"><h4>شبکه و انتقال OpenVPN</h4><label class="field check-field"><input name="udpEnable" type="checkbox" checked> فعال‌سازی UDP</label><label class="field check-field"><input name="tcpEnable" type="checkbox" checked> فعال‌سازی TCP</label><label class="field check-field"><input name="separatePorts" type="checkbox"> پورت جداگانه TCP</label>'+field("پورت TCP (در حالت پورت جداگانه)","tcpPort","number",false,'value="1194" min="1" max="65535"')+field("نام نمایشی پروفایل","friendlyName","text",false)+field("DNS 1","dns1","text",false,'value="8.8.8.8"')+field("DNS 2","dns2","text",false,'value="8.8.4.4"')+field("MTU","mtu","number",true,'value="1500" min="1200" max="1500"')+'</div><div class="inbound-section"><h4>گواهی‌ها و رمزنگاری</h4><p class="muted">گواهی‌های CA و سرور را می‌توانی به‌صورت امن روی خود موتور بسازی؛ سپس این مقادیر همراه تنظیمات اینباند ذخیره می‌شوند.</p><button class="secondary" type="button" id="generate-openvpn-certs">✦ تولید خودکار گواهی و کلید</button><label class="field">CA Certificate PEM<textarea name="caCert" rows="4" required placeholder="-----BEGIN CERTIFICATE-----"></textarea></label><label class="field">CA Private Key PEM<textarea name="caKey" rows="4" required placeholder="-----BEGIN PRIVATE KEY-----"></textarea></label><label class="field">Server Certificate PEM<textarea name="serverCert" rows="4" required placeholder="-----BEGIN CERTIFICATE-----"></textarea></label><label class="field">Server Private Key PEM<textarea name="serverKey" rows="4" required placeholder="-----BEGIN PRIVATE KEY-----"></textarea></label><label class="field check-field"><input name="tlsCryptEnable" type="checkbox" checked> فعال‌سازی TLS-Crypt</label><label class="field">TLS-Crypt Key (اختیاری در صورت غیرفعال بودن) <textarea name="tlsCrypt" rows="3"></textarea></label><label class="field">مجموعه رمزنگاری<select name="cipherMode"><option value="new">مدرن (پیشنهادی)</option><option value="all">سازگاری گسترده</option><option value="old">دستگاه‌های قدیمی</option></select></label></div>';
 if(["openconnect","sstp","ikev2"].includes(protocol)){
  const title=protocol==="openconnect"?"OpenConnect / ocserv":protocol==="sstp"?"SSTP / accel-ppp":"IKEv2 / strongSwan";
  const certButton=protocol==="openconnect"?"generate-openconnect-cert":protocol==="sstp"?"generate-sstp-cert":"generate-ikev2-cert";
  const note=protocol==="ikev2"?"گواهی خودامضا است؛ CA را روی دستگاه کاربر نصب کنید. برای گواهی معتبر عمومی، گواهی و کلید مسیر فایل را از تنظیمات پیشرفته وارد کنید.":"گواهی خودامضا برای شروع ساخته می‌شود؛ برای Windows و برخی کلاینت‌ها باید CA یا گواهی سرور را به‌عنوان مورد اعتماد نصب کنید.";
  let extra="";
  if(protocol==="ikev2")extra='<label class="field">روش احراز هویت<select name="authMode"><option value="eap-mschapv2">نام کاربری و رمز عبور (EAP-MSCHAPv2)</option><option value="psk">کلید مشترک (PSK)</option></select></label>'+field("PSK (فقط در حالت PSK)","psk","text",false)+field("Server Address / Remote ID","serverAddr","text",false,'placeholder="vpn.example.com"')+field("پورت NAT-T","nattPort","number",true,'value="4500" min="1" max="65535"');
  return base+'<div class="inbound-section"><h4>تنظیمات '+title+'</h4>'+field("DNS 1","dns1","text",false,'value="8.8.8.8"')+field("DNS 2","dns2","text",false,'value="8.8.4.4"')+field("MTU","mtu","number",true,protocol==="openconnect"?'value="1420" min="1200" max="1500"':'value="1400" min="1200" max="1500"')+field("حداکثر دستگاه همزمان هر کاربر","userLimit","number",true,'value="10" min="0" max="64"')+extra+'</div><div class="inbound-section"><h4>گواهی و کلید سرور</h4><p class="muted">'+note+'</p><button class="secondary" type="button" id="'+certButton+'">✦ تولید گواهی و کلید روی سرور</button><label class="field">Server Certificate PEM<textarea name="certificate" rows="5" required placeholder="-----BEGIN CERTIFICATE-----"></textarea></label><label class="field">Server Private Key PEM<textarea name="key" rows="5" required placeholder="-----BEGIN PRIVATE KEY-----"></textarea></label><label class="field">CA Certificate PEM<textarea name="caCert" rows="4" '+(protocol==="ikev2"?"required":"")+' placeholder="-----BEGIN CERTIFICATE-----"></textarea></label></div>';
 }
 if(["vless","vmess","trojan","shadowsocks","anytls","tuic","hysteria","hysteria2"].includes(protocol))return base+'<div class="inbound-section"><h4>انتقال و امنیت Xray</h4><div class="form-grid"><label class="field">انتقال<select name="transport"><option value="tcp">TCP</option><option value="ws">WebSocket</option><option value="grpc">gRPC</option></select></label><label class="field">امنیت اتصال<select name="security"><option value="none">بدون TLS</option><option value="tls">TLS</option><option value="reality">Reality</option></select></label></div>'+field("SNI / دامنه","serverName","text",false)+field("مسیر WebSocket","wsPath","text",false,'value="/"')+field("Host Header","wsHost","text",false)+field("نام سرویس gRPC","serviceName","text",false)+field("Fingerprint","fingerprint","text",false,'value="chrome"')+field("Reality Public Key","publicKey","text",false)+field("Reality Short ID","shortId","text",false)+field("TLS Certificate File","certificateFile","text",false)+field("TLS Key File","keyFile","text",false)+field("Reality Private Key","privateKey","text",false)+'</div><details class="advanced-json"><summary>تنظیمات پیشرفته JSON</summary><label class="field">Settings JSON<textarea name="settings" rows="5"></textarea></label><label class="field">Stream Settings JSON<textarea name="streamSettings" rows="5"></textarea></label><label class="field">Sniffing JSON<textarea name="sniffing" rows="3"></textarea></label></details>';
 return base+'<div class="inbound-section"><h4>تنظیمات پروتکل</h4><p class="muted">این پروتکل هنوز فرم اختصاصی در AMIN PANEL ندارد. برای جلوگیری از ساخت پیکربندی ناقص، فعلاً فقط از طریق تنظیمات پیشرفته JSON قابل ارسال است.</p><details class="advanced-json" open><summary>تنظیمات JSON</summary><label class="field">Settings JSON<textarea name="settings" rows="6">{}</textarea></label></details></div>';
}
function openForm(kind){
 $("modal-error").textContent="";
 $("data-form").replaceChildren();
 $("modal-title").textContent=kind==="nodes"?"ثبت نود جدید":kind==="clients"?"افزودن کاربر واقعی":"ساخت اینباند واقعی";
 let html="";
 if(kind==="clients"){
  if(!inbounds.length){$("modal-error").textContent="ابتدا باید یک inbound واقعی در موتور VPN ایجاد شود.";return}
  const choices=inbounds.map(x=>'<option value="'+x.id+'">'+String(x.remark||("Inbound "+x.id)).replace(/[&<>"]/g,"")+' (#'+x.id+')</option>').join("");
  html='<label class="field">اینباند<select name="inboundId" required>'+choices+'</select></label>';
 }else if(kind==="nodes"){
  html=field("نام نمایشی نود","name")+field("IP عمومی / نمایشی نود","address")+field("آدرس اتصال Agent (برای تونل SSH مثلاً 127.0.0.1)","agentAddress","text",false,'placeholder="خالی = همان IP نود"')+field("پورت Agent","agentPort","number",true,'value="8787" min="1" max="65535"')+field("توکن امن Agent (حداقل ۳۲ نویسه)","agentToken","password",true,'minlength="32" autocomplete="new-password"')+'<label class="field check-field"><input name="agentTLS" type="checkbox"> اتصال Agent با HTTPS</label><p class="muted">HTTP فقط برای IP خصوصی یا localhost مجاز است. برای نود عمومی از HTTPS با گواهی معتبر استفاده کن.</p>';
 }else{
  html=inboundProtocolFields("vless");
 }
 $("data-form").innerHTML=html+'<button class="primary" type="submit">ذخیره اطلاعات</button>';
 if(kind==="inbounds"){
  const form=$("data-form");
  const applyProtocol=protocol=>{
   const name=form.elements.name?.value||"",port=form.elements.port?.value||"",listen=form.elements.listen?.value||"";
   form.innerHTML=inboundProtocolFields(protocol)+'<button class="primary" type="submit">ساخت اینباند واقعی</button>';
   form.elements.protocol.value=protocol;form.elements.name.value=name;const defaultPorts={vless:443,vmess:443,trojan:443,shadowsocks:8388,anytls:443,tuic:443,hysteria:443,hysteria2:443,naive:443,wireguard:51820,l2tp:1701,"l2tp-raw":1701,pptp:1723,openvpn:1194,openconnect:443,sstp:443,ikev2:500,"wg-c":51820,amneziawg:51820,gre:15547,mtproto:443,ssh:22};form.elements.port.value=port||String(defaultPorts[protocol]||443);form.elements.listen.value=listen;
   const d=inboundDefaults(protocol);
   if(form.elements.settings)form.elements.settings.value=JSON.stringify(d.settings,null,2);
   if(form.elements.ipsecPsk)form.elements.ipsecPsk.value=d.settings.ipsecPsk||randomToken(24);
   if(form.elements.streamSettings)form.elements.streamSettings.value=JSON.stringify(d.streamSettings,null,2);
   if(form.elements.sniffing)form.elements.sniffing.value=JSON.stringify(d.sniffing,null,2);
   const pskButton=form.querySelector("#regenerate-ipsec-psk");
   if(pskButton)pskButton.addEventListener("click",()=>{form.elements.ipsecPsk.value=randomToken(24)});
   const certButton=form.querySelector("#generate-openvpn-certs");
   if(certButton)certButton.addEventListener("click",async()=>{
    certButton.disabled=true;certButton.textContent="در حال تولید امن گواهی‌ها…";
    try{const certs=await api("/api/v1/engine/openvpn-certificates",{method:"POST",body:"{}"});for(const key of ["caCert","caKey","serverCert","serverKey","tlsCrypt"])if(form.elements[key])form.elements[key].value=certs[key]||"";certButton.textContent="✓ گواهی‌ها تولید شدند";}
    catch(err){$("modal-error").textContent="تولید گواهی ناموفق بود: "+err.message;certButton.disabled=false;certButton.textContent="✦ تلاش دوباره برای تولید گواهی"}
   });
   const certificateGenerators={
    openconnect:{button:"generate-openconnect-cert",url:"/api/v1/engine/openconnect-certificates",label:"OpenConnect"},
    sstp:{button:"generate-sstp-cert",url:"/api/v1/engine/sstp-certificates",label:"SSTP"},
    ikev2:{button:"generate-ikev2-cert",url:"/api/v1/engine/ikev2-certificates",label:"IKEv2"}
   };
   const generator=certificateGenerators[protocol];
   if(generator){const button=form.querySelector("#"+generator.button);if(button)button.addEventListener("click",async()=>{
    button.disabled=true;button.textContent="در حال تولید امن گواهی…";
    try{const cert=await api(generator.url,{method:"POST",body:"{}"});if(form.elements.certificate)form.elements.certificate.value=cert.certificate||"";if(form.elements.key)form.elements.key.value=cert.key||"";if(form.elements.caCert)form.elements.caCert.value=cert.caCert||"";button.textContent="✓ گواهی تولید شد"}
    catch(err){$("modal-error").textContent="تولید گواهی "+generator.label+" ناموفق بود: "+err.message;button.disabled=false;button.textContent="✦ تلاش دوباره برای تولید گواهی"}
   })}
   if(form.elements.protocol)form.elements.protocol.addEventListener("change",e=>applyProtocol(e.target.value));
  };
  applyProtocol("vless");
 }
 if(kind==="clients"){
  const picker=$("data-form").querySelector('[name="inboundId"]');
  const renderFields=()=>{
   const selected=inbounds.find(x=>Number(x.id)===Number(picker.value));
   if(!selected)return;
   $("modal-title").textContent="افزودن کاربر — "+(selected.remark||selected.protocol);
   $("data-form").innerHTML='<label class="field">اینباند<select name="inboundId" required>'+inbounds.map(x=>'<option value="'+x.id+'">'+String(x.remark||("Inbound "+x.id)).replace(/[&<>"]/g,"")+' (#'+x.id+')</option>').join("")+'</select></label>'+clientEditorMarkup(selected.protocol)+'<p class="muted">سهمیه، تاریخ انقضا و محدودیت IP مستقیماً در حساب موتور ثبت می‌شوند.</p>';
   const newPicker=$("data-form").elements.inboundId;newPicker.value=String(selected.id);
   fillClientEditor($("data-form"),selected.protocol,{email:"user-"+randomToken(4),enable:true,totalGB:0,expiryTime:0,limitIp:0});
   if(role==="reseller"&&resellerInfo){
    const quotaField=$("data-form").elements.quotaGB;if(quotaField){quotaField.min=String(resellerInfo.minCreateGb||0);quotaField.step="0.1";if(!resellerInfo.unlimited)quotaField.min=String(Math.max(0,resellerInfo.minCreateGb||0));}
    const quotaLabel=$("data-form").querySelector('[name="quotaGB"]')?.closest("label");if(quotaLabel)quotaLabel.firstChild.textContent=resellerInfo.unlimited?"سهمیه (GB؛ صفر = نامحدود)":"سهمیه (GB؛ محدود به اعتبار نماینده)";
    if(Number(resellerInfo.daysPerGb)>0){const expiry=$("data-form").elements.expiresAt?.closest("label");if(expiry)expiry.hidden=true;const note=document.createElement("p");note.className="muted";note.textContent="مدت حساب به‌صورت اجباری محاسبه می‌شود: هر GB برابر "+resellerInfo.daysPerGb+" روز. تاریخ انقضا توسط سامانه تعیین خواهد شد.";const grid=$("data-form").querySelector(".form-grid");if(grid)grid.after(note);const q=$("data-form").elements.quotaGB;if(q)q.addEventListener("input",()=>{note.textContent="مدت حساب: "+((Number(q.value)||0)*resellerInfo.daysPerGb).toFixed(1)+" روز"});}
   }
   const mode=clientMode(selected.protocol);
   if(mode==="password")$("data-form").elements.password.value=randomToken(24);
   else if(mode==="auth")$("data-form").elements.auth.value=randomToken(24);
   else if(mode==="userpass"||selected.protocol==="ssh")$("data-form").elements.password.value=randomToken(16);
   if(mode==="shadowsocks")$("data-form").elements.password.value=randomToken(24);
   if(mode==="id")$("data-form").elements.id.value=["vless","vmess","wireguard","tuic"].includes(selected.protocol)?randomUUID():"user-"+randomToken(5);
   if(mode==="userpass")$("data-form").elements.id.value="user-"+randomToken(5);
   newPicker.addEventListener("change",renderFields);
  };
  picker.addEventListener("change",renderFields);renderFields();
 }
 $("modal").classList.remove("hidden");
 $("data-form").onsubmit=async e=>{
  e.preventDefault();
  const obj=Object.fromEntries(new FormData(e.target).entries());
  if(kind==="nodes"){obj.agentPort=Number(obj.agentPort);obj.agentTLS=!!e.target.elements.agentTLS?.checked;}
  else if(kind==="clients"){
   obj.inboundId=Number(obj.inboundId);
  }else{
   obj.port=Number(obj.port);obj.enabled=true;
   try{
    let settings={},streamSettings={},sniffing={};
    if(obj.protocol==="l2tp"){
     if(e.target.elements.ipsecEnable.checked&&String(obj.ipsecPsk||"").trim().length<16)throw Error("کلید IPsec باید حداقل ۱۶ نویسه باشد");
     settings={...inboundDefaults("l2tp").settings,ipsecEnable:!!e.target.elements.ipsecEnable.checked,ipsecPsk:obj.ipsecPsk||"",allowRaw:!!e.target.elements.allowRaw.checked,ipRanges:(obj.ipRanges||"").split(/[\\n,]+/).map(x=>x.trim()).filter(Boolean),dns1:obj.dns1||"8.8.8.8",dns2:obj.dns2||"8.8.4.4",mtu:Number(obj.mtu)||1400,userLimit:Number(obj.userLimit)||0,clients:[]};
    }else if(obj.protocol==="openvpn"){
     if(!e.target.elements.udpEnable.checked&&!e.target.elements.tcpEnable.checked)throw Error("حداقل یکی از UDP یا TCP باید فعال باشد");
     if(!obj.caCert||!obj.caKey||!obj.serverCert||!obj.serverKey)throw Error("برای OpenVPN باید CA و Server Certificate و کلیدهای خصوصی PEM وارد شوند");
     settings={...inboundDefaults("openvpn").settings,udpEnable:!!e.target.elements.udpEnable.checked,tcpEnable:!!e.target.elements.tcpEnable.checked,separatePorts:!!e.target.elements.separatePorts.checked,tcpPort:Number(obj.tcpPort)||obj.port,tlsCryptEnable:!!e.target.elements.tlsCryptEnable.checked,friendlyName:obj.friendlyName||"",dns1:obj.dns1||"8.8.8.8",dns2:obj.dns2||"8.8.4.4",mtu:Number(obj.mtu)||1500,caCert:obj.caCert,caKey:obj.caKey,serverCert:obj.serverCert,serverKey:obj.serverKey,tlsCrypt:obj.tlsCrypt||"",cipherMode:obj.cipherMode||"new",ciphers:obj.cipherMode==="new"?["AES-256-GCM","AES-128-GCM","CHACHA20-POLY1305"]:inboundDefaults("openvpn").settings.ciphers,clients:[]};
    }else if(["openconnect","sstp","ikev2"].includes(obj.protocol)){
     const defaults=inboundDefaults(obj.protocol).settings;
     if(!obj.certificate||!obj.key)throw Error("برای این پروتکل باید Certificate و Private Key تولید یا وارد شوند");
     if(obj.protocol==="ikev2"&&!obj.caCert)throw Error("برای IKEv2 گواهی CA الزامی است");
     settings={...defaults,dns1:obj.dns1||"8.8.8.8",dns2:obj.dns2||"8.8.4.4",mtu:Number(obj.mtu)||(obj.protocol==="openconnect"?1420:1400),tlsUseFile:false,certificate:obj.certificate,key:obj.key,caCert:obj.caCert||"",userLimit:Number(obj.userLimit)||10,clients:[]};
     if(obj.protocol==="ikev2"){settings.authMode=obj.authMode||"eap-mschapv2";settings.psk=obj.authMode==="psk"?(obj.psk||""):"";settings.serverAddr=obj.serverAddr||"";settings.nattPort=Number(obj.nattPort)||4500;if(settings.authMode==="psk"&&settings.psk.length<16)throw Error("IKEv2 PSK باید حداقل ۱۶ نویسه باشد");}
     streamSettings={};sniffing={};
    }else{
     const defaults=inboundDefaults(obj.protocol);
     settings=defaults.settings;
     if(obj.settings)settings=JSON.parse(obj.settings);
     const xrayProtocols=["vless","vmess","trojan","shadowsocks","anytls","tuic","hysteria","hysteria2","naive","wireguard"];
     if(xrayProtocols.includes(obj.protocol)){
      const transport=obj.transport||"tcp",security=obj.security||"none";streamSettings={network:transport,security};
      if(transport==="ws")streamSettings.wsSettings={path:obj.wsPath||"/",headers:obj.wsHost?{Host:obj.wsHost}:{}};
      if(transport==="grpc")streamSettings.grpcSettings={serviceName:obj.serviceName||"",multiMode:false};
      if(security==="tls"){if(!obj.serverName||!obj.certificateFile||!obj.keyFile)throw Error("برای TLS دامنه، مسیر Certificate و مسیر Key الزامی است");streamSettings.tlsSettings={serverName:obj.serverName,fingerprint:obj.fingerprint||"chrome",certificates:[{certificateFile:obj.certificateFile,keyFile:obj.keyFile}]};}
      if(security==="reality"){if(!obj.serverName||!obj.privateKey)throw Error("برای Reality دامنه و Private Key الزامی است");streamSettings.realitySettings={show:false,dest:obj.serverName+":443",xver:0,serverNames:[obj.serverName],privateKey:obj.privateKey,shortIds:obj.shortId?[obj.shortId]:[""],publicKey:obj.publicKey||""};}
      sniffing={enabled:false,destOverride:["http","tls","quic","fakedns"],metadataOnly:false,routeOnly:false};
     }else{streamSettings=defaults.streamSettings||{};sniffing=defaults.sniffing||{};}
    }
    obj.settings=settings;obj.streamSettings=streamSettings;obj.sniffing=sniffing;
   }catch(err){$("modal-error").textContent=err.message||"تنظیمات پروتکل معتبر نیست";return}
  }
  try{
   const url=kind==="nodes"?"/api/v1/nodes":kind==="clients"?(role==="reseller"?"/api/v1/reseller/clients":"/api/v1/engine/clients"):"/api/v1/engine/inbounds";
   const body=kind==="nodes"?obj:kind==="clients"?{inboundId:obj.inboundId,settings:{clients:[readClientEditor(e.target,inbounds.find(x=>Number(x.id)===obj.inboundId)?.protocol||"vless",{})]}}:{name:obj.name,protocol:obj.protocol,port:obj.port,listen:obj.listen||"",enabled:obj.enabled,settings:obj.settings,streamSettings:obj.streamSettings,sniffing:obj.sniffing};
   await api(url,{method:"POST",body:JSON.stringify(body)});
   $("modal").classList.add("hidden");if(role==="reseller"){await loadResellerView();page="reseller";render()}else{await loadAll();render()}
  }catch(err){$("modal-error").textContent=err.message}
 };
}
$("modal-close").addEventListener("click",()=>$("modal").classList.add("hidden"));$("modal").addEventListener("click",e=>{if(e.target===$("modal"))$("modal").classList.add("hidden")});
const clockNode=$("clock");if(clockNode){const tick=()=>{clockNode.textContent=new Date().toLocaleTimeString("fa-IR",{hour12:false})};tick();setInterval(tick,1000)}
boot();
