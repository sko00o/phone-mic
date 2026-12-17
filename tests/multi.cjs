// Exercise the real browser worker, preflight, independent session keys and PCM.
const {chromium,webkit}=require("playwright");
const fs=require("node:fs"),assert=require("node:assert/strict");
const file=process.argv[2];
const state=()=>JSON.parse(fs.readFileSync(file));
const delay=ms=>new Promise(ok=>setTimeout(ok,ms));
async function until(label,condition){
  for(let i=0;i<120;i++){if(condition(state()))return;await delay(80)}
  throw Error(label+" timed out: "+JSON.stringify(state().map(x=>[x.Active,x.Muted,x.Frames,x.Played])));
}
async function test(engine,name){
  const b=await engine.launch({headless:true});
  try{
    const page=await b.newPage({ignoreHTTPSErrors:true,viewport:{width:375,height:740},isMobile:true,hasTouch:true,locale:name==="Chromium"?"zh-CN":"en-US"});
    page.setDefaultTimeout(7500);
    const errors=[];
    page.on("pageerror",e=>errors.push(e.message));
    page.on("console",e=>{if(e.type()==="error")console.log(name,e.text().slice(0,180))});
    await page.addInitScript(()=>{
      const keep=[];
      Object.defineProperty(navigator,"mediaDevices",{value:{getUserMedia:async()=>{
        const ac=new AudioContext(),osc=ac.createOscillator(),dest=ac.createMediaStreamDestination();
        osc.connect(dest);osc.start();ac.resume();keep.push(ac,osc,dest);return dest.stream;
      }}});
    });
    const initial=state();
    await page.goto(initial[0].URL);
    await page.waitForSelector("#mic");
    async function add(target,pin){
      if(!await page.isVisible("#target"))await page.click("summary");
      await page.fill("#target",target);
      await page.fill("#other-pin",pin);
      await page.click("#link");
    }
    await add("https://example.org/","00000000");
    await page.waitForSelector("#add-error");
    for(let i=1;i<=2;i++){
      await add(new URL(initial[i].URL).origin,initial[i].PIN);
      await page.waitForSelector("#outputs li:nth-child("+i+"), #add-error");
      if(await page.isVisible("#add-error"))throw Error(await page.innerText("#add-error"));
    }
    assert.equal(await page.isVisible("#more"),false);
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
    await page.click("#mic");
    await until("3 audio sources",s=>s.every(x=>x.Routing && x.Played>=38400 && x.Level>0.02));
    await page.click("#mic");await until("3 muted",s=>s.every(x=>x.Muted));
    const frames=state().map(x=>x.Frames);
    await delay(380);assert.deepEqual(state().map(x=>x.Frames),frames);
    await page.click("#mic");await until("3 resumed",s=>s.every((x,i)=>!x.Muted&&x.Frames>frames[i]+9600));
    fs.writeFileSync(file+".rotate","");
    await until("revoked",s=>!s[2].Active);
    const start=state()[0].Frames;
    await page.locator("#outputs li").last().getByText(name==="Chromium"?/已断开/:/Disconnected/).waitFor();
    await until("two still live",s=>s[0].Frames>start+14400 && s[1].Active && s[1].Played>0 && !s[2].Active);
    await page.locator("#outputs button").first().click();
    await until("explicit remove",s=>s[0].Active&&!s[1].Active&&!s[2].Active);
    await page.click("#stop");await until("all stopped",s=>s.every(x=>!x.Active));
    assert.deepEqual(errors,[]);
    console.log(name,"PASS three destinations / mute / resume / revoked peer / remove / stop");
  }finally{await b.close()}
}
(async()=>{await test(chromium,"Chromium");await test(webkit,"WebKit")})().catch(e=>{console.error(e);process.exitCode=1});
