const protocolNames=["PPTP","L2TP RAW","L2TP / IPsec","OpenVPN","OpenConnect","SSTP","IKEv2","WireGuard","AmneziaWG","GRE","MTProto","SSH"];
fetch("/api/v1/capabilities").then(r=>r.json()).then(data=>{
 const root=document.getElementById("protocols");
 root.replaceChildren();
 const enabled=new Set((data.protocols||[]).map(p=>typeof p==="string"?p:p.name));
 protocolNames.forEach(name=>{
  const item=document.createElement("span");
  item.textContent=name+" · "+(enabled.has(name)?"READY":"NOT ENABLED");
  root.appendChild(item);
 });
}).catch(()=>{
 document.getElementById("protocols").textContent="API unavailable";
});
