const $=id=>document.getElementById(id);
const protocolList=[["pptp","PPTP"],["l2tp-raw","L2TP RAW"],["l2tp","L2TP / IPsec"],["openvpn","OpenVPN"],["openconnect","OpenConnect"],["sstp","SSTP"],["ikev2","IKEv2 / IPsec"],["wg-c","WireGuard (kernel)"],["amneziawg","AmneziaWG"],["gre","GRE"],["mtproto","MTProto Proxy"],["ssh","SSH Tunnel"]];
let page="overview",nodes=[],inbounds=[],clients=[],engineError="",clientError="";
async function api(url,opts={}){const headers={"Content-Type":"application/json",...(opts.headers||{})};if(opts.method&&opts.method!=="GET")headers["X-AMIN-REQUEST"]="1";const r=await fetch(url,{...opts,headers,credentials:"same-origin"});let d={};try{d=await r.json()}catch{}if(!r.ok)throw Error(d.error||"درخواست انجام نشد");return d}
function showAuth(setup){$("auth").classList.remove("hidden");$("app").classList.add("hidden");$("auth-caption").textContent=setup?"ساخت حساب مدیر اصلی (حداقل ۱۲ نویسه برای رمز عبور)":"ورود به مرکز مدیریت شبکه";$("auth-submit").textContent=setup?"ساخت مدیر و ورود":"ورود امن";$("password").autocomplete=setup?"new-password":"current-password"}
async function boot(){try{const s=await api("/api/v1/auth/status");if(!s.authenticated){showAuth(s.setupRequired);$("auth-form").dataset.setup=s.setupRequired?"1":"0";return} $("auth").classList.add("hidden");$("app").classList.remove("hidden");$("admin-name").textContent=s.username||"مدیر";await loadAll();render()}catch(e){showAuth(false);$("auth-error").textContent=e.message}}
$("auth-form").addEventListener("submit",async e=>{e.preventDefault();$("auth-error").textContent="";const body={username:$("username").value,password:$("password").value};try{await api($("auth-form").dataset.setup==="1"?"/api/v1/auth/setup":"/api/v1/auth/login",{method:"POST",body:JSON.stringify(body)});await boot()}catch(err){$("auth-error").textContent=err.message}});
$("logout").addEventListener("click",async()=>{try{await api("/api/v1/auth/logout",{method:"POST",body:"{}"})}finally{showAuth(false)}});
async function loadAll(){nodes=await api("/api/v1/nodes");try{inbounds=await api("/api/v1/engine/inbounds");engineError=""}catch(e){inbounds=[];engineError=e.message}try{clients=await api("/api/v1/engine/clients");clientError=""}catch(e){clients=[];clientError=e.message}const o=await api("/api/v1/overview");const clientRows=Array.isArray(clients)?clients:[];$("node-count").textContent=o.nodes.toLocaleString("fa-IR");$("inbound-count").textContent=inbounds.length.toLocaleString("fa-IR");$("client-count").textContent=clientRows.length.toLocaleString("fa-IR")}
function render(){document.querySelectorAll(".nav").forEach(b=>b.classList.toggle("active",b.dataset.page===page));const titles={overview:"نمای کلی",nodes:"سرورها و نودها",inbounds:"اینباندها",clients:"کاربران",protocols:"پروتکل‌ها"};$("page-title").textContent=titles[page];$("section-title").textContent=page==="overview"?"مدیریت شبکه":titles[page];$("add-action").classList.toggle("hidden",page==="overview"||page==="protocols");$("add-action").textContent=page==="nodes"?"＋ افزودن نود":page==="clients"?"＋ افزودن کاربر":"＋ افزودن اینباند";$("notice").classList.toggle("hidden",page!=="overview"&&page!=="inbounds");$("protocol-grid").classList.toggle("hidden",page!=="protocols");$("view").classList.toggle("hidden",page==="protocols");if(page==="protocols"){renderProtocols();return}if(page==="nodes")table(["نام نود","آدرس","پورت Agent","وضعیت"],nodes.map(n=>[n.name,n.address,n.agentPort,n.status]));else if(page==="inbounds")renderEngineInbounds();else if(page==="clients")renderEngineClients();else table(["بخش","تعداد","توضیح"],[["نودها",nodes.length,"سرورهای ثبت‌شده"],["اینباندها",inbounds.length,"اینباندهای واقعی موتور VPN"],["کاربران",clients.length,"حساب‌های ثبت‌شده"]])}
function table(head,rows){const wrap=$("view");wrap.replaceChildren();if(!rows.length){const p=document.createElement("div");p.className="empty";p.textContent="هنوز موردی ثبت نشده است.";wrap.append(p);return}const t=document.createElement("table");t.className="data-table";const thead=document.createElement("thead"),tr=document.createElement("tr");head.forEach(v=>{const th=document.createElement("th");th.textContent=v;tr.append(th)});thead.append(tr);t.append(thead);const body=document.createElement("tbody");rows.forEach(row=>{const tr=document.createElement("tr");row.forEach(v=>{const td=document.createElement("td");td.textContent=String(v??"—");tr.append(td)});body.append(tr)});t.append(body);wrap.append(t)}
function renderEngineInbounds(){const wrap=$("view");wrap.replaceChildren();if(engineError){const p=document.createElement("div");p.className="empty";p.textContent="اتصال به موتور واقعی VPN برقرار نیست: "+engineError+" — سرویس موتور باید نصب و پیکربندی شود.";wrap.append(p);return}if(!inbounds.length){const p=document.createElement("div");p.className="empty";p.textContent="هنوز اینباند واقعی روی موتور VPN ساخته نشده است.";wrap.append(p);return}const t=document.createElement("table");t.className="data-table";const h=document.createElement("thead"),hr=document.createElement("tr");["شناسه","نام","پروتکل","پورت","وضعیت","عملیات"].forEach(v=>{const th=document.createElement("th");th.textContent=v;hr.append(th)});h.append(hr);t.append(h);const b=document.createElement("tbody");inbounds.forEach(x=>{const tr=document.createElement("tr");[x.id,x.remark,x.protocol,x.port,x.enable?"فعال":"غیرفعال"].forEach(v=>{const td=document.createElement("td");td.textContent=String(v??"—");tr.append(td)});const td=document.createElement("td"),btn=document.createElement("button");btn.className="primary";btn.textContent="حذف";btn.addEventListener("click",async()=>{if(!confirm("اینباند واقعی حذف شود؟"))return;try{await api("/api/v1/engine/inbounds/"+x.id,{method:"DELETE",body:"{}"});await loadAll();render()}catch(e){alert(e.message)}});td.append(btn);tr.append(td);b.append(tr)});t.append(b);wrap.append(t)}
function editEngineClient(x){
 $("modal-error").textContent="";
 $("modal-title").textContent="ویرایش کاربر — "+(x.email||x.identity);
 $("data-form").innerHTML='<label class="field">تنظیمات کامل کاربر (JSON)<textarea name="settings" rows="14" required></textarea></label><button class="primary" type="submit">ذخیره تغییرات</button>';
 $("data-form").querySelector("textarea").value=JSON.stringify(x.raw,null,2);
 $("modal").classList.remove("hidden");
 $("data-form").onsubmit=async e=>{
  e.preventDefault();$("modal-error").textContent="";
  let client;try{client=JSON.parse(new FormData(e.target).get("settings"))}catch{$("modal-error").textContent="JSON معتبر نیست";return}
  try{
   await api("/api/v1/engine/clients/"+x.inboundId+"/"+encodeURIComponent(x.identity),{method:"PATCH",body:JSON.stringify({settings:{clients:[client]}})});
   $("modal").classList.add("hidden");await loadAll();render();
  }catch(err){$("modal-error").textContent=err.message}
 };
}
function renderEngineClients(){
 const wrap=$("view");wrap.replaceChildren();
 if(clientError){const p=document.createElement("div");p.className="empty";p.textContent="دریافت کاربران از موتور VPN ممکن نیست: "+clientError;wrap.append(p);return}
 if(!clients.length){const p=document.createElement("div");p.className="empty";p.textContent="هنوز کاربری روی اینباندهای موتور VPN ثبت نشده است.";wrap.append(p);return}
 const t=document.createElement("table");t.className="data-table";
 const h=document.createElement("thead"),hr=document.createElement("tr");
 ["نام کاربر","اینباند","پروتکل","شناسه اتصال","وضعیت","حجم مصرفی","عملیات"].forEach(v=>{const th=document.createElement("th");th.textContent=v;hr.append(th)});h.append(hr);t.append(h);
 const b=document.createElement("tbody");
 clients.forEach(x=>{
  const tr=document.createElement("tr");
  const used=Number(x.up||0)+Number(x.down||0);
  [x.email||x.username||"—",x.inboundName||("#"+x.inboundId),x.protocol,x.identity,x.enable===false?"غیرفعال":"فعال",(used/1073741824).toFixed(2)+" GB"].forEach(v=>{const td=document.createElement("td");td.textContent=String(v??"—");tr.append(td)});
  const td=document.createElement("td"),edit=document.createElement("button"),del=document.createElement("button");
  edit.className="primary";edit.textContent="ویرایش";edit.addEventListener("click",()=>editEngineClient(x));
  del.textContent="حذف";del.addEventListener("click",async()=>{if(!confirm("کاربر "+(x.email||x.identity)+" از اینباند حذف شود؟"))return;try{await api("/api/v1/engine/clients/"+x.inboundId+"/"+encodeURIComponent(x.identity),{method:"DELETE",body:"{}"});await loadAll();render()}catch(e){alert(e.message)}});
  td.append(edit,del);tr.append(td);b.append(tr);
 });
 t.append(b);wrap.append(t);
}
function renderProtocols(){const root=$("protocol-grid");root.replaceChildren();protocolList.forEach(([id,name])=>{const c=document.createElement("article");c.className="protocol";const b=document.createElement("b");b.textContent=name;const s=document.createElement("small");s.textContent="در انتظار تکمیل اتصال عملیاتی";const p=document.createElement("p");p.textContent="موتور اصلی این پروتکل در کد منبع متصل شده است؛ فعال‌سازی نهایی از طریق نصب موتور و تست اتصال واقعی انجام می‌شود.";c.append(b,s,p);root.append(c)})}
document.querySelectorAll(".nav").forEach(b=>b.addEventListener("click",()=>{page=b.dataset.page;render()}));
$("add-action").addEventListener("click",()=>openForm(page));
function field(label,name,type="text",required=true,extra=""){return '<label class="field">'+label+'<input name="'+name+'" type="'+type+'" '+(required?"required":"")+' '+extra+'></label>'}
function openForm(kind){
 $("modal-error").textContent="";
 $("data-form").replaceChildren();
 $("modal-title").textContent=kind==="nodes"?"ثبت نود جدید":kind==="clients"?"افزودن کاربر واقعی":"ساخت اینباند واقعی";
 let html="";
 if(kind==="clients"){
  if(!inbounds.length){$("modal-error").textContent="ابتدا باید یک inbound واقعی در موتور VPN ایجاد شود.";return}
  const choices=inbounds.map(x=>'<option value="'+x.id+'">'+String(x.remark||("Inbound "+x.id)).replace(/[&<>"]/g,"")+' (#'+x.id+')</option>').join("");
  html='<label class="field">اینباند<select name="inboundId" required>'+choices+'</select></label><label class="field">اطلاعات کاربر مطابق پروتکل انتخاب‌شده (JSON)<textarea name="settings" rows="9" required>{\n  "clients": [\n    {\n      "id": "UUID_OR_PROTOCOL_ID",\n      "email": "username",\n      "enable": true\n    }\n  ]\n}</textarea></label>';
 }else if(kind==="nodes"){
  html=field("نام نمایشی نود","name")+field("آدرس IP نود","address")+field("پورت Agent","agentPort","number",true,'value="8787" min="1" max="65535"');
 }else{
  const opts=protocolList.map(x=>'<option value="'+x[0]+'">'+x[1]+'</option>').join("");
  html=field("نام اینباند","name")+'<label class="field">پروتکل<select name="protocol">'+opts+'</select></label>'+field("پورت","port","number",true,'min="1" max="65535"')+field("Listen IP (خالی = همه آدرس‌ها)","listen","text",false)+'<label class="field">تنظیمات اختصاصی پروتکل (JSON)<textarea name="settings" rows="5">{}</textarea></label>';
 }
 $("data-form").innerHTML=html+'<button class="primary" type="submit">ذخیره اطلاعات</button>';
 if(kind==="clients"){
  const picker=$("data-form").querySelector('[name="inboundId"]');
  const editor=$("data-form").querySelector('[name="settings"]');
  const template=()=>{
   const selected=inbounds.find(x=>Number(x.id)===Number(picker.value));
   const protocol=selected?.protocol||"vless";
   const client={email:"username",enable:true,totalGB:0,expiryTime:0,limitIp:0};
   if(["l2tp","pptp","openvpn","openconnect","sstp","ikev2","ssh"].includes(protocol)){client.id="username";client.password="CHANGE_ME";}
   else if(["trojan","anytls","naive"].includes(protocol)){client.password="CHANGE_ME";}
   else if(protocol==="shadowsocks"){client.method="chacha20-ietf-poly1305";client.password="CHANGE_ME";}
   else if(["vless","vmess"].includes(protocol)){client.id=crypto.randomUUID();}
   else{client.id="username";}
   editor.value=JSON.stringify({clients:[client]},null,2);
  };
  picker.addEventListener("change",template);template();
 }
 $("modal").classList.remove("hidden");
 $("data-form").onsubmit=async e=>{
  e.preventDefault();
  const obj=Object.fromEntries(new FormData(e.target).entries());
  if(kind==="nodes")obj.agentPort=Number(obj.agentPort);
  else if(kind==="clients"){
   obj.inboundId=Number(obj.inboundId);
   try{obj.settings=JSON.parse(obj.settings)}catch{$("modal-error").textContent="JSON کاربر معتبر نیست";return}
  }else{
   obj.port=Number(obj.port);obj.enabled=true;
   try{obj.settings=JSON.parse(obj.settings||"{}")}catch{$("modal-error").textContent="JSON تنظیمات معتبر نیست";return}
  }
  try{
   const url=kind==="nodes"?"/api/v1/nodes":kind==="clients"?"/api/v1/engine/clients":"/api/v1/engine/inbounds";
   const body=kind==="nodes"?obj:kind==="clients"?{inboundId:obj.inboundId,settings:obj.settings}:{name:obj.name,protocol:obj.protocol,port:obj.port,listen:obj.listen||"",enabled:obj.enabled,settings:obj.settings};
   await api(url,{method:"POST",body:JSON.stringify(body)});
   $("modal").classList.add("hidden");await loadAll();render();
  }catch(err){$("modal-error").textContent=err.message}
 };
}
$("modal-close").addEventListener("click",()=>$("modal").classList.add("hidden"));$("modal").addEventListener("click",e=>{if(e.target===$("modal"))$("modal").classList.add("hidden")});
boot();
