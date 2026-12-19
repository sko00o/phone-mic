// Record the actual browser client with a test tone and the rendered SwiftUI states.
// Loopback only. No camera, host microphone, real network address or usable QR.
const { chromium } = require("playwright");
const fs = require("node:fs");
const path = require("node:path");
const assert = require("node:assert/strict");
const file = process.env.TEST_PHONE_FILE;
const chinese = process.argv.includes("--zh-CN");
const posterOnly = process.argv.includes("--poster-only");
const dir = path.dirname(file);
const status = () => JSON.parse(fs.readFileSync(file));
const wait = ms => new Promise(ok => setTimeout(ok, ms));

async function until(test) {
  for (let i=0; i<120; ++i) {
    if (test()) return;
    await wait(100);
  }
  throw Error("Demo check timed out");
}

const layout = `
body{height:100vh;position:relative;overflow:hidden;background:
 radial-gradient(ellipse at 80% 95%,#25655a2b,transparent 67%),
 radial-gradient(ellipse at 0 0,#183f3d,transparent 62%),#06161c}
main{position:absolute;right:73px;top:41px;width:378px;height:766px;min-height:0;
 border:1px solid #426362;background:radial-gradient(ellipse at 50% 38%,#113b3b 0%,#091d22 72%);
 border-radius:39px;box-shadow:0 0 0 7px #0d252b,0 0 0 8px #45615d,0 20px 65px #00101490;
 padding:28px 23px}
h1{font-size:30px}
#mic{width:154px;margin:34px auto 22px}
aside{position:absolute;left:72px;top:50px;width:675px}
aside b{color:var(--accent);letter-spacing:2.1px;font-size:14px;font-weight:600}
aside h2{font-size:42px;line-height:1.12;margin:14px 0 10px;letter-spacing:-1.55px;font-weight:640}
aside p{font-size:19px;color:#c1dad5;letter-spacing:-.25px}
aside img{display:block;position:absolute;width:656px;top:152px;border-radius:20px;
 box-shadow:0 0 0 1px #365657,0 18px 56px #0013156b}
aside small{position:absolute;top:745px;color:#9db8b5;font-size:14px;letter-spacing:.08px}
main[data-touch] #mic,main[data-finish] #stop{transform:scale(.95);outline:5px solid white;outline-offset:5px}
`;

async function demo() {
  await until(()=>fs.existsSync(file));
  const info=status();
  assert.equal(new URL(info.URL).hostname, "127.0.0.1");
  const browser = await chromium.launch({headless:true});
  try {
    const viewport = {width:1280,height:848};
    const ctx = await browser.newContext({
      viewport, locale:chinese?"zh-CN":"en-US", ignoreHTTPSErrors:true,
      recordVideo:posterOnly?undefined:{dir,size:viewport}
    });
    const page = await ctx.newPage();
    const opened = Date.now();
    page.setDefaultTimeout(4000);
    await page.route("**/style.css", route => route.fulfill({
      contentType:"text/css", body: fs.readFileSync("web/style.css","utf8")+layout
    }));
    for (const stage of ["idle","live","muted"]) {
      await page.route("**/"+stage+".png", route => route.fulfill({path:".cache/preview-"+stage+".png"}));
    }
    // This oscillator goes only into a MediaStream. Nothing plays on the speakers.
    await page.addInitScript(() => {
      Object.defineProperty(navigator,"mediaDevices",{value:{getUserMedia:async()=>{
        const ac = new AudioContext(), osc=ac.createOscillator(), gain=ac.createGain();
        const dest=ac.createMediaStreamDestination();
        osc.connect(gain);gain.connect(dest);osc.start();
        for(let i=0;i<600;i++){
          const f = .5+.5*Math.sin(i*.46)*Math.cos(i*.08);
          gain.gain.linearRampToValueAtTime(.004+.43*f*f*f,ac.currentTime+.04*i);
        }
        await ac.resume();
        return dest.stream;
      }}});
    });
    await page.goto(info.URL);
    await page.waitForSelector("#mic");
    await page.evaluate(()=>{
      document.querySelector("#host").textContent="macOS · 192.0.2.8:47831";
      const caption=document.createElement("aside");
      caption.innerHTML="<b></b><h2></h2><p></p><img><small>macOS receiver preview &nbsp; · &nbsp; Example QR and PIN &nbsp; · &nbsp; Synthetic audio</small>";
      document.body.append(caption);
    });
    async function show(stage,step,title,description) {
      await page.evaluate(async ([stage,step,title,description])=>{
        const q=s=>document.querySelector("aside "+s);
        q("b").textContent="PHONE MIC     /     "+step;
        q("h2").textContent=title;
        q("p").textContent=description;
        q("img").src="/"+stage+".png";
        await q("img").decode();
      },[stage,step,title,description]);
    }
    async function tap(finish=false) {
      const attr=finish?"data-finish":"data-touch";
      await page.locator("main").evaluate((el,key)=>el.setAttribute(key,""),attr);
      await wait(240);
      await page.click(finish?"#stop":"#mic");
      await page.locator("main").evaluate((el,key)=>el.removeAttribute(key),attr);
    }
    async function poster() {
      await tap();
      await until(()=>status().Frames>125000 && status().Active);
      await wait(1600);
      if (chinese) {
        await page.locator("aside small").evaluate(el=>{
          el.textContent="macOS 接收端预览  ·  示例二维码与配对码  ·  合成测试音频";
        });
        await show("live","局域网传音","让手机变成无线麦克风","支持 macOS、Windows 和 Linux，手机扫码即用，无需安装 App。");
      } else {
        await show("live","LOCAL NETWORK","Your phone as a wireless mic","For macOS, Windows, and Linux. No mobile app required.");
      }
      await wait(180);
      assert(!await page.evaluate(()=>document.body.innerText.includes("127.0.0.1")));
      assert(await page.evaluate(()=>document.querySelector("aside p").getBoundingClientRect().bottom <
        document.querySelector("aside img").getBoundingClientRect().top));
      await page.screenshot({path:path.join(dir, chinese?"preview.zh-CN.png":"preview.png")});
      await tap(true);
      await until(()=>!status().Active);
    }
    if (posterOnly) {
      await poster();
      await ctx.close();
      return;
    }
    await show("idle","01   PAIR","Scan the QR code on your computer","Join the same network and verify the receiver’s certificate.");
    await wait(480);
    const start=Date.now();
    await wait(2650);
    await show("idle","02   START","Tap the microphone","Allow microphone access. Keep the page open on your phone.");
    await wait(1800);
    await tap();
    await until(()=>status().Active && status().Frames>0);
    await show("live","03   INPUT","Choose Phone Mic in your app","On Windows, choose CABLE Output after installing VB-CABLE.");
    await until(()=>status().Played>110000);
    await wait(1200);
    await show("live","04   MUTE","Tap once to mute","The microphone button controls every paired computer.");
    await wait(1000);
    await tap();
    await until(()=>status().Muted);
    await show("muted","04   MUTE","The microphone is muted","Tap again to resume sending audio.");
    await wait(2350);
    const before=status().Frames;
    await tap();
    await until(()=>!status().Muted && status().Frames>before);
    await show("live","05   RESUME","Audio is flowing again","Watch the level on your phone or in your recording app.");
    await wait(3000);
    await tap(true);
    await until(()=>!status().Active);
    await show("idle","06   STOP","Stop streaming when you’re done","Reset the PIN on your computer to invalidate the pairing link.");
    await wait(2750);
    const end=Date.now();
    await wait(850);
    await poster();
    const video=page.video();
    await ctx.close();
    await video.saveAs(path.join(dir,"movie.webm"));
    fs.writeFileSync(path.join(dir,"start"),String((start-opened)/1000));
    fs.writeFileSync(path.join(dir,"duration"),String((end-start)/1000));
  } finally { await browser.close(); fs.writeFileSync(file+".done",""); }
}
demo().catch(e=>{ console.error(e.message); process.exitCode=1; });
