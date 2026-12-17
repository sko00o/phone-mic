"use strict";
const $=id=>document.getElementById(id);
const chinese=/^zh(?:-|$)/i.test(navigator.language);
const t=(zh,en)=>chinese?zh:en;
if(!chinese){
  document.documentElement.lang="en";
  document.title="Phone Mic";
  for(const el of document.querySelectorAll("[data-en]"))el.textContent=el.dataset.en;
  $("pin").setAttribute("aria-label","Pairing PIN");
  $("wave").setAttribute("aria-label","Live level");
  $("target").placeholder="IP address or HTTPS URL";
}
const ui=$("console"), wave=$("wave"), draw=wave.getContext("2d");
const samples=new Array(61).fill(0);
let key=location.hash.slice(1), run=null, routeReady=false;
$("host").textContent=location.hostname;
function error(text=""){$("error").hidden=!text;$("error").textContent=text}
function route(text,warn=false){$("route").textContent=text;$("route").className=warn?"warning":""}
// A separate queue and sequence per device keeps a slow link from stalling
// the microphone. An optional output that fails stays disconnected until
// the user pairs it again. Keys are kept only in this page's memory.
const extras = new Map();
let adding = false;
const platforms = {windows:"Windows",darwin:"macOS",linux:"Linux"};
let platform = "";
function updateOutputs(){
  $("more").hidden = !!run || extras.size >= 2;
  $("outputs").hidden = !extras.size;
  $("link").disabled = adding || !!run;
  $("mic").disabled = adding || ui.dataset.mode === "waiting";
}
function outputError(msg=""){
  $("add-error").hidden = !msg;
  $("add-error").textContent = msg;
}
function parseTarget(input){
  const m = /^(?:https:\/\/)?(\d+\.\d+\.\d+\.\d+)(?::([0-9]{1,5}))?\/?$/i.exec(input.trim());
  if(!m) return null;
  const [a,b] = m[1].split(".").map(Number);
  if(!m[1].split(".").every(x=>String(+x)===x && +x<=255))return null;
  const port = Number(m[2] || 47831);
  if(port < 1024 || port > 65535) return null;
  const localTest = location.hostname === "127.0.0.1" && m[1] === location.hostname;
  if(!localTest && a!==10 && !(a===172 && b>=16 && b<=31) && !(a===192 && b===168))return null;
  return m[1]+":"+port;
}
class Output {
  constructor(host){
    this.host=host;
    this.next=0;
    this.waiting=new Map();
    this.worker=new Worker("/output.js?target="+encodeURIComponent(host));
    this.worker.onerror=e=>{e.preventDefault();this.destroy()};
    this.worker.onmessage=({data:{id,status,value}})=>{
      const done=this.waiting.get(id);
      if(done)done(status,value);
    };
  }
  post(path,token,seq,body){
    return new Promise((resolve,reject)=>{
      if(this.dead)return reject({status:0});
      const id=++this.next;
      const done=(status,value)=>{
        clearTimeout(timer);
        this.waiting.delete(id);
        if(status===200 || status===204)resolve(value);else reject({status});
      };
      const timer=setTimeout(()=>done(0),4500);
      this.waiting.set(id,done);
      this.worker.postMessage({id,path,token,seq,body});
    });
  }
  destroy(){
    this.dead=true;
    this.key="";
    this.worker.terminate();
    for(const done of this.waiting.values())done(0);
  }
  attach(info){
    this.key=info.key;
    this.name=platforms[info.platform] || "Phone Mic";
    this.row=document.createElement("li");
    const label=document.createElement("div");
    label.textContent=this.name+" · "+this.host;
    this.state=document.createElement("small");
    label.append(this.state);
    const remove=document.createElement("button");
    remove.type="button";remove.textContent=t("移除", "Remove");
    remove.onclick=()=>{
      extras.delete(this.host);this.row.remove();this.stop(true);updateOutputs();
    };
    this.row.append(label,remove);$("outputs").append(this.row);
    this.show(info.driver?t("已配对", "Paired"):t("已配对 · 仅测音量", "Paired · Meter only"),!info.driver);
  }
  show(msg,warn=false){
    this.state.textContent=msg;
    this.state.className=warn?"warning":"";
  }
  fail(stream){
    if(this.stream!==stream)return;
    this.stop(true);
    this.show(t("已断开 · 移除后重新配对", "Disconnected · Remove and pair again"),true);
  }
  async start(r){
    if(this.dead)return;
    const stream={r,seq:0,flight:0,played:0};
    this.stream=stream;
    this.show(t("正在连接", "Connecting"));
    try {
      const info=await this.post("start",this.key);
      if(this.stream!==stream){
        await this.post("stop",info.session).catch(()=>{});
        return;
      }
      stream.session=info.session;
      if(r.muted)await this.toggle(r,true);
      if(this.stream===stream && !r.muted)this.show(info.driver?t("正在传音", "Streaming"):t("仅测音量", "Meter only"),!info.driver);
    }catch{this.fail(stream)}
  }
  send(r,buf){
    const s=this.stream;
    if(!s?.session || s.r!==r || s.paused || s.flight>=4)return;
    s.flight++;
    this.post("audio",s.session,s.seq++,buf).catch(()=>this.fail(s)).finally(()=>s.flight--);
  }
  async check(r){
    const s=this.stream;
    if(!s?.session || s.r!==r || s.checking)return;
    s.checking=true;
    try {
      const v=await this.post("alive",s.session);
      if(this.stream!==s)return;
      if(r.muted)this.show(t("已静音", "Muted"));
      else if(!v.driver)this.show(t("仅测音量 · 请检查驱动", "Meter only · Check driver"),true);
      else if(v.played>s.played)this.show(t("音频已送达", "Audio delivered"));
      else this.show(t("等待应用收音", "Waiting for an app"));
      s.played=v.played;
    }catch{this.fail(s)}finally{s.checking=false}
  }
  async toggle(r,mute){
    const s=this.stream;
    if(!s?.session || s.r!==r)return;
    s.paused=true;
    try {
      await this.post(mute?"mute":"resume",s.session,s.seq);
      if(this.stream!==s)return;
      s.paused=mute;
      this.show(mute?t("已静音", "Muted"):t("正在传音", "Streaming"));
    }catch{this.fail(s)}
  }
  stop(drop=false){
    const s=this.stream;
    this.stream=null;
    if(!this.dead)this.show(t("已停止", "Stopped"));
    const done=s?.session ? this.post("stop",s.session).catch(()=>{}) : Promise.resolve();
    if(drop){
      this.key="";
      done.then(()=>this.destroy());
    }
  }
}
$("add").onsubmit=async event=>{
  event.preventDefault();
  if(adding || run || extras.size>=2)return;
  const host=parseTarget($("target").value);
  if(!host)return outputError(t("请输入同一局域网内的 IPv4 地址，默认端口为 47831。", "Enter a local IPv4 address. The default port is 47831."));
  if(host===location.host || extras.has(host))return outputError(t("这台电脑已在列表中。", "This computer is already in the list."));
  adding=true;updateOutputs();outputError();$("link").textContent=t("配对中…", "Pairing…");
  let out;
  try {
    out=new Output(host);
    const info=await out.post("pair",$("other-pin").value.trim());
    if(info.busy)throw {status:409};
    out.attach(info);extras.set(host,out);
    $("add").reset();$("more").open=false;
  }catch(e){
    out?.destroy();
    outputError(e.status===401?t("该电脑的配对码不正确。", "Incorrect PIN for that computer."):e.status===429?t("请稍后重试。", "Please try again later."):e.status===409?t("该电脑正在接收另一部手机的音频。", "That computer is receiving audio from another phone."):t("连接失败，请检查地址、证书信任及两端版本。", "Check the address, certificate trust and receiver versions."));
  }finally{
    $("other-pin").value="";adding=false;$("link").textContent=t("配对这台电脑", "Pair computer");updateOutputs();
  }
};

function inputName(){return platform==="windows"?"CABLE Output":"Phone Mic"}
function mutedInput(){return inputName()+t(" · 静音"," · Muted")}
function setMode(mode){
  ui.dataset.mode=mode;
  const live=mode==="live", muted=mode==="muted", waiting=mode==="waiting";
  updateOutputs();
  $("stop").hidden=!run;
  $("pill").textContent=live?t("传音中", "Live"):muted?t("已静音", "Muted"):waiting?t("正在连接", "Connecting"):t("已配对", "Paired");
  $("title").textContent=live?t("正在传音", "Streaming"):muted?t("麦克风已静音", "Microphone muted"):waiting?t("正在准备", "Getting ready"):t("准备就绪", "Ready to stream");
  $("hint").textContent=live?t("对着手机说话，观察下方音量", "Speak into your phone and watch the level"):muted?t("点击下方按钮继续传音", "Tap the microphone to resume"):waiting?t("请允许浏览器使用麦克风", "Allow this page to use the microphone"):t("点击麦克风并允许浏览器使用它", "Tap the mic and allow microphone access");
  const act=live?t("点击静音", "Tap to mute"):muted?t("继续传音", "Resume"):waiting?t("连接中…", "Connecting…"):t("开始传音", "Start streaming");
  $("action").textContent=act;
  $("mic").setAttribute("aria-label",act);
  if(!live){samples.fill(0);meter(0)}
  if(!routeReady)route(t("仅测音量 · 请检查驱动", "Meter only · Check driver"),true);
  else if(muted)route(mutedInput());
  else if(live)route(t("等待接收","Waiting for audio"));
  else if(!run)route(inputName());
}
function meter(level){
  samples.shift();samples.push(Math.min(1,Math.sqrt(level)*1.85));
  draw.clearRect(0,0,wave.width,wave.height);
  samples.forEach((v,i)=>{
    const h=Math.max(3,v*88);
    draw.beginPath();draw.strokeStyle=v>.02?"#92f6cc":"#3a6060";draw.lineCap="round";draw.lineWidth=5;
    draw.moveTo(20+10*i,50-h/2);draw.lineTo(20+10*i,50+h/2);draw.stroke()
  })
}
async function post(path,token,body=null,seq){
  const headers={"X-Phone-Key":token};
  if(seq!==undefined)headers["X-Sequence"]=String(seq);
  const c=new AbortController(),timer=setTimeout(()=>c.abort(),3500);
  try{
    const res=await fetch("/"+path,{method:"POST",headers,body,cache:"no-store",redirect:"error",signal:c.signal,credentials:"omit",keepalive:path==="stop"});
    if(!res.ok)throw Object.assign(new Error("http"),{status:res.status});
    return res.status===204?null:await res.json()
  }finally{clearTimeout(timer)}
}
function promptPair(msg){
  ui.hidden=true;$("pairing").hidden=false;$("pill").textContent=t("待配对", "Pairing");error(msg);
}
async function pair(code){
  try{
    error();const info=await post("pair",code);
    key=info.key;
    platform=info.platform;
    $("host").textContent=(platforms[platform]||t("主设备", "Primary"))+" · "+location.host;
    $("pin").value="";
    // Fragments stay on this phone and are not sent with page requests.
    history.replaceState(null,"","/#"+key);
    routeReady=info.driver;
    $("pairing").hidden=true;ui.hidden=false;setMode("idle");
    if(info.busy)error(t("另一部手机正在传音，请先断开它。", "Disconnect the other phone before starting."))
  }catch(e){
    promptPair(e.status===401?t("配对码不正确或已更新，请查看接收端。", "Incorrect or expired PIN. Check the receiver."):e.status===429?t("尝试过多，请稍后再试或直接扫码。", "Too many attempts. Try later or scan the QR code."):t("无法连接，请检查手机与电脑是否在同一局域网。", "Check that the phone and computer are on the same network."))
  }
}
$("form").onsubmit=event=>{event.preventDefault();pair($("pin").value.trim())};
function explain(e){
  if(e.status===409)return t("另一部手机正在传音，请先断开它。", "Disconnect the other phone before starting.");
  if(e.status===401)return t("连接已失效，请重新扫描电脑上的二维码。", "Pairing expired. Scan the QR code again.");
  if(e.name==="NotAllowedError" || e.name==="SecurityError")return t("请在浏览器的网站设置里允许使用麦克风。如果 Safari 拒绝本地证书，请查看电脑上的证书说明。", "Allow the microphone in browser site settings. If Safari rejects the certificate, check Certificates on the computer.");
  if(e.name==="NotFoundError" || e.name==="NotReadableError")return t("麦克风不可用，请先结束通话或关闭占用麦克风的应用。", "Microphone unavailable. End any calls or close other recording apps.");
  return e.userMessage || t("传音中断，请检查局域网并重新开始。", "Stream interrupted. Check your network and start again.")
}
async function keepAwake(r){
  try{const lock=await navigator.wakeLock.request("screen");if(run===r)r.lock=lock;else lock.release()}catch{}
}
function end(r,why=""){
  if(!r || r!==run)return;
  run=null;
  clearInterval(r.timer);clearTimeout(r.permissionTimer);
  for(const out of extras.values())out.stop();
  if(r.session)post("stop",r.session).catch(()=>{});
  if(r.stream)r.stream.getTracks().forEach(t=>t.stop());
  if(r.node){r.node.disconnect();if(r.node.port)r.node.port.onmessage=null;else r.node.onaudioprocess=null}
  if(r.source)r.source.disconnect();
  if(r.ctx)r.ctx.close().catch(()=>{});
  if(r.lock)r.lock.release().catch(()=>{});
  setMode("idle");error(why)
}
function fail(r,e){
  if(run!==r)return;
  end(r,explain(e));
  if(e.status===401)promptPair(explain(e))
}
function packet(r,block){
  if(run!==r || r.muted || !r.session)return;
  if(r.skipNext){r.skipNext=false;return}
  const buf=new ArrayBuffer(3840), pcm=new DataView(buf);
  let energy=0;
  for(let j=0;j<1920;j++){
    const pos=j*block.length/1920,k=Math.floor(pos),a=block[k],b=block[k+1]??a;
    const x=Math.min(1,Math.max(-1,a+(b-a)*(pos-k)));
    energy+=x*x;pcm.setInt16(2*j,Math.round(x*32767),true)
  }
  meter(Math.sqrt(energy/1920));
  r.lastPacket=performance.now();
  for(const out of extras.values())out.send(r,buf);
  if(r.inFlight>=4)return;
  r.inFlight++;
  post("audio",r.session,buf,r.seq++).catch(e=>fail(r,e)).finally(()=>r.inFlight--)
}
async function connect(r){
  const ctx=r.ctx;
  r.source=ctx.createMediaStreamSource(r.stream);
  if(ctx.audioWorklet){
    try{
      await ctx.audioWorklet.addModule("/mic.js");
      if(run!==r)return;
      r.node=new AudioWorkletNode(ctx,"phone-mic",{channelCount:1,channelCountMode:"explicit",outputChannelCount:[1]});
      r.node.port.onmessage=event=>packet(r,event.data)
    }catch{ /* older mobile WebKit can disallow worklet modules */ }
  }
  if(!r.node){
    const frame=new Float32Array(Math.round(ctx.sampleRate*.04));let at=0;
    r.node=ctx.createScriptProcessor(1024,1,1);
    r.node.onaudioprocess=e=>{
      const audio=e.inputBuffer.getChannelData(0);
      for(const x of audio){frame[at++]=x;if(at===frame.length){packet(r,frame);at=0}}
    }
  }
  r.source.connect(r.node);r.node.connect(ctx.destination)
}
async function heartbeat(r){
  if(r.checking || run!==r)return;
  r.checking=true;
  for(const out of extras.values())out.check(r);
  try{
    if(!r.muted && performance.now()-r.lastPacket>4000)throw {userMessage:t("手机未提供音频，请保持浏览器在前台并重新开始。", "No audio from the phone. Keep this page visible and try again.")};
    const s=await post("alive",r.session);
    if(run!==r)return;
    if(!s.driver)route(t("仅测音量 · 请检查驱动", "Meter only · Check driver"),true);
    else if(r.muted)route(mutedInput());
    else if(s.played>r.played)route(platform==="windows"?t("请选择 CABLE Output", "Select CABLE Output"):s.default?t("Phone Mic · 已设为默认", "Phone Mic · Default"):t("请选择 Phone Mic", "Select Phone Mic"));
    else route(t("等待应用收音", "Waiting for an app"));
    r.played=s.played
  }catch(e){fail(r,e)}finally{r.checking=false}
}
async function start(){
  error();
  const Audio=window.AudioContext||window.webkitAudioContext;
  if(!window.isSecureContext || !navigator.mediaDevices?.getUserMedia || !Audio){
    error(t("请用 Safari 或 Chrome 打开电脑生成的 HTTPS 地址，检查证书和麦克风权限。", "Open the receiver's HTTPS address in Safari or Chrome. Check certificate trust and microphone permission."));return
  }
  if(adding || run)return;
  const r={seq:0,inFlight:0,muted:false,played:0};
  run=r;setMode("waiting");
  try{
    try{r.ctx=new Audio({sampleRate:48000,latencyHint:"interactive"})}catch{r.ctx=new Audio()}
    const ready=r.ctx.resume().catch(()=>{});
    r.permissionTimer=setTimeout(()=>end(r,t("等待超时，请检查浏览器麦克风权限。", "Request timed out. Check microphone permission.")),45000);
    const media=await navigator.mediaDevices.getUserMedia({audio:{channelCount:1,noiseSuppression:true,echoCancellation:true,autoGainControl:true},video:false});
    if(run!==r || document.hidden){media.getTracks().forEach(t=>t.stop());end(r,t("请保持网页在前台。", "Keep this page visible."));return}
    r.stream=media;r.stream.getAudioTracks()[0].onended=()=>end(r,t("麦克风连接已结束。", "Microphone disconnected."));
    await ready;if(run!==r)return;
    await connect(r);if(run!==r)return;
    const info=await post("start",key);
    if(run!==r){post("stop",info.session).catch(()=>{});return}
    clearTimeout(r.permissionTimer);
    r.session=info.session;routeReady=info.driver;r.lastPacket=performance.now();
    for(const out of extras.values())out.start(r);
    r.timer=setInterval(()=>heartbeat(r),1200);setMode("live");keepAwake(r)
  }catch(e){fail(r,e)}
}
async function toggle(r){
  if(r.changing || !r.session)return;
  r.changing=true;
  try{
    if(!r.muted){
      r.muted=true;r.stream.getAudioTracks()[0].enabled=false;setMode("muted");
      await Promise.all([post("mute",r.session,null,r.seq),...[...extras.values()].map(out=>out.toggle(r,true))])
    }else{
      await Promise.all([post("resume",r.session,null,r.seq),...[...extras.values()].map(out=>out.toggle(r,false))]);if(run!==r)return;
      r.skipNext=true;r.lastPacket=performance.now();r.stream.getAudioTracks()[0].enabled=true;r.muted=false;setMode("live")
    }
  }catch(e){fail(r,e)}finally{r.changing=false}
}
$("mic").onclick=()=>run?toggle(run):start();
$("stop").onclick=()=>end(run);
window.addEventListener("pagehide",()=>end(run));
document.addEventListener("visibilitychange",()=>{if(document.hidden && run?.stream)end(run,t("网页转入后台，传音已停止。", "Streaming stopped when this page went into the background."))});
if(key)pair(key);else promptPair("");
