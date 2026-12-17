// Hermetic phone client integration test. No real camera/mic or user browser.
const { chromium, webkit } = require("playwright");
const fs=require("node:fs"), assert=require("node:assert/strict");
const file=process.env.TEST_PHONE_FILE;
const state=()=>JSON.parse(fs.readFileSync(file));
const sleep=ms=>new Promise(resolve=>setTimeout(resolve,ms));
async function until(test){for(let i=0;i<80;i++){if(test())return;await sleep(100)}throw Error("test timed out")}
async function test(engine,name,size){
  const b=await engine.launch({headless:true,args:name==="chromium"?["--use-fake-device-for-media-stream","--use-fake-ui-for-media-stream"]:[]});
  try{
    const ctx=await b.newContext({ignoreHTTPSErrors:true,viewport:size,isMobile:true,hasTouch:true,deviceScaleFactor:1,locale:name==="chromium"?"en-US":"zh-CN"});
    const p=await ctx.newPage();
    p.setDefaultTimeout(7000);
    p.on("pageerror",e=>console.log("page error:",e.message));
    p.on("console",msg=>{if(msg.type()==="error")console.log(msg.text())});
    if(name==="webkit")await p.addInitScript(()=>{
        // Safari engine running an explicit tone source; no system capture permission.
        const streams=[];
        Object.defineProperty(navigator,"mediaDevices",{value:{getUserMedia:async()=>{
            const ctx=new AudioContext({sampleRate:44100}),osc=ctx.createOscillator(),dest=ctx.createMediaStreamDestination();
            osc.connect(dest);osc.start();ctx.resume();streams.push(ctx,osc,dest);return dest.stream;
        }}});
    });
    const info=state();
    if(name==="webkit"){
        await p.goto(info.URL.split("#")[0]);await p.fill("#pin",info.PIN);await p.click("form button")
    }else await p.goto(info.URL);
    await p.waitForSelector("#mic");
    const en=name==="chromium";
    assert.equal(await p.locator("html").getAttribute("lang"),en?"en":"zh-CN");
    assert.equal(await p.locator("#mic").getAttribute("aria-label"),en?"Start streaming":"开始传音");
    assert.equal(await p.textContent("summary"),en?"Add another computer":"添加其他电脑");
    if(process.env.PHONE_SCREENSHOTS)await p.screenshot({path:".cache/"+name+"-idle.png",fullPage:true});
    await p.click("#mic");
    try {
      await until(()=>state().Frames>48000);
      await until(()=>state().Level>0.0001);
      console.log(name,"frames",state().Frames,"level",state().Level,"played",state().Played);assert(state().Played>0 && state().Routing && state().Default);
      if(process.env.PHONE_SCREENSHOTS)await p.screenshot({path:".cache/"+name+"-live.png",fullPage:true});
      assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
      await p.click("#mic");await until(()=>state().Muted);
      assert.equal(await p.textContent("#title"),en?"Microphone muted":"麦克风已静音");
      assert.match(await p.textContent("#route"),en?/Muted/:/静音/);
      const n=state().Frames;await sleep(500);assert.equal(state().Frames,n);
      await p.click("#mic");await until(()=>state().Frames>n);
      assert.doesNotMatch(await p.textContent("#route"),/Muted|静音/);
      await p.click("#stop");await until(()=>!state().Active);
      console.log(name,"PASS pair / start / sound / mute / resume / stop")
    }catch(e){console.log(await p.evaluate(()=>[run?.ctx?.state,!!run?.stream,!!run?.node,run?.seq,window.isSecureContext,typeof navigator.mediaDevices?.getUserMedia]));console.log(await p.locator("body").innerText());throw e}
  }finally{await b.close()}
}
(async()=>{
  await until(()=>fs.existsSync(file));
  try{
    await test(chromium,"chromium",{width:390,height:844});
    await test(webkit,"webkit",{width:375,height:667})
  }finally{fs.writeFileSync(file+".done","")}
})().catch(err=>{console.error(err);process.exitCode=1});
