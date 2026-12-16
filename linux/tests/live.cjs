/* Test a controlled Linux installation from a separate host. Pass a verified
   SSH alias and a private test directory containing tests/measure.py. */
"use strict";
const {chromium,webkit} = require(process.env.PLAYWRIGHT_MODULE || "playwright");
const {spawn,execFileSync}=require("node:child_process");
const readline=require('node:readline');
const assert=require('node:assert/strict');
const path=require('node:path');
const [host,dir]=process.argv.slice(2);
assert(/^[a-zA-Z0-9_.]+$/.test(host) && /^\/[a-zA-Z0-9_.\-/]+$/.test(dir));
const opts=['-o','BatchMode=yes','-o','StrictHostKeyChecking=yes','-o','UserKnownHostsFile='+path.join(process.env.HOME,'.ssh/known_hosts'),'-o','UpdateHostKeys=no','-o','ForwardAgent=no','-o','ClearAllForwardings=yes','-o','ConnectTimeout=5',host];
const call=cmd=>JSON.parse(execFileSync('ssh',[...opts,'~/.local/bin/phone-mic '+cmd],{timeout:7000,encoding:'utf8'}));
const sleep=ms=>new Promise(ok=>setTimeout(ok,ms));
async function until(fn,label,timeout=6500){
 const end=Date.now()+timeout;
 while(Date.now()<end){if(fn())return;await sleep(75)}
 throw Error('timeout for '+label);
}
async function exercise(engine,freq,backend){
 const info=call('pair-json');
 assert(info.Default&&info.Driver&&!info.Active&&!info.Reading);
 const browser=await engine.launch({headless:true});
 let p,reader;
 const samples=[];
 try{
  const context=await browser.newContext({isMobile:true,hasTouch:true,ignoreHTTPSErrors:true,viewport:{width:390,height:844}});
  p=await context.newPage();
  p.setDefaultTimeout(6000);
  await p.addInitScript(frequency=>{
    const pins=[];
    Object.defineProperty(navigator,'mediaDevices',{value:{getUserMedia:async()=>{
     const a=new AudioContext({sampleRate:48000}),t=a.createOscillator(),g=a.createGain(),out=a.createMediaStreamDestination();
     t.frequency.value=frequency;g.gain.value=.25;t.connect(g);g.connect(out);t.start();await a.resume();pins.push(a,t,g,out);return out.stream;
    }}});
  },freq);
  if(engine===webkit){
    await p.goto(info.Address);
    await p.fill('#pin',info.PIN);await p.click('form button');
  }else await p.goto(info.Link);
  await p.waitForSelector('#mic');
  assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
  reader=spawn('ssh',[...opts,'cd '+dir+' && exec timeout 25s python3 -u tests/measure.py '+backend],{stdio:['ignore','pipe','inherit']});
  readline.createInterface({input:reader.stdout}).on('line',line=>samples.push(line.split(' ').map(Number)));
  await until(()=>samples.length>=3,'silence baseline');
  assert(samples.every(([r])=>r<12));
  assert(call('json').Reading);
  await p.click('#mic');
  const match=([v,h])=>v>4200&&Math.abs(h-freq)<=12;
  await until(()=>samples.filter(match).length>=10,'tone');
  const live=call('json');
  assert(live.Active&&live.Driver&&live.Default&&live.Reading&&live.Played>24000&&live.Accepted>=live.Played);
  assert.equal(await p.locator('#error').isVisible(),false);
  await p.click('#mic');
  const at=samples.length;
  await until(()=>samples.length>at+6&&samples.slice(-4).every(([r])=>r<12),'muted');
  assert(call('json').Muted);
  const resume=samples.length;
  await p.click('#mic');
  await until(()=>samples.slice(resume).filter(match).length>=6,'resumed');
  await p.click('#stop');
  const after=samples.length;
  await until(()=>samples.length>after+5&&samples.slice(-4).every(([r])=>r<12),'stopped');
  assert(!call('json').Active);
  console.log(engine.name()+' -> '+backend+' PASS',JSON.stringify({freq,frames:live.Frames,rendered:live.Played,dropped:live.Dropped,matchedWindows:samples.filter(match).length,peakRMS:Math.max(...samples.map(x=>x[0])),muted:true,stopped:true}));
 }catch(e){
  console.log('Test stage failed:',e.name,String(e.message).replace(/#[^ ]+/g,'#…').slice(0,190));
  console.log('Sample stats',samples.slice(-22));
  if(p){console.log('status',await p.locator('#error').textContent().catch(()=>'?'));if(await p.locator('#stop').isVisible().catch(()=>false))await p.click('#stop').catch(()=>{});}
  throw new Error('Linux browser test failed');
 }finally{
  if(reader)reader.kill('SIGTERM');
  await browser.close();
 }
}
(async()=>{
 await exercise(chromium,500,'pulse');
 await until(()=>!call('json').Reading,'capture stopped',10000);
 if(!process.env.PHONE_MIC_CHROMIUM_ONLY)await exercise(webkit,750,'pipewire');
 await until(()=>!call('json').Reading,'capture stopped',10000);
})().catch(e=>{console.error(e.message);process.exitCode=1});
