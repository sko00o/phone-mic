// Check the static site from a GitHub Pages-style project subpath, with no external requests.
"use strict";
const assert = require("node:assert/strict");
const http = require("node:http");
const fs = require("node:fs");
const path = require("node:path");
const { chromium, webkit } = require("playwright");
const root = path.resolve(__dirname, "../docs");
const types = {".html":"text/html", ".css":"text/css", ".js":"text/javascript", ".png":"image/png", ".mp4":"video/mp4"};
const files = ["index.html", "site.css", "site.js", ...fs.readdirSync(path.join(root, "media")).map(f => "media/" + f)];
const server = http.createServer((req, res) => {
  const url = new URL(req.url, "http://127.0.0.1");
  const name = url.pathname.substring("/phone-mic/".length) || "index.html";
  if (!url.pathname.startsWith("/phone-mic/") || !files.includes(name)) return res.writeHead(404).end();
  const p = path.join(root, name);
  const type = types[path.extname(p)];
  const size = fs.statSync(p).size;
  const range = /^bytes=(\d+)-(\d*)$/.exec(req.headers.range || "");
  const start = range ? Number(range[1]) : 0;
  const end = range && range[2] ? Math.min(size - 1,Number(range[2])) : size - 1;
  if (start > end) return res.writeHead(416).end();
  if (range) res.setHeader("Content-Range", "bytes " + start + "-" + end + "/" + size);
  res.writeHead(range?206:200, {"Content-Type":type, "Accept-Ranges":"bytes", "Content-Length":end-start+1});
  fs.createReadStream(p,{start,end}).pipe(res);
});
const packages = {mac:"macOS-universal.zip", windows:"Windows-x86_64.zip",linux:"Linux-x86_64.tar.gz"};
const base = "https://github.com/sko00o/phone-mic/releases/latest/download/PhoneMic-";

async function check(engine, locale, width, url) {
  const browser = await engine.launch();
  try {
    const page = await browser.newPage({locale,viewport:{width,height:844},reducedMotion:"reduce"});
    page.setDefaultTimeout(6000);
    const failures = [];
    page.on("pageerror",e=>failures.push(e.message));
    page.on("response",r=>{ if (r.status()>=400) failures.push(r.url()); });
    await page.route("**/*",async route=>{
      const target = new URL(route.request().url());
      // WebKit uses same-origin blob URLs internally for the video player.
      if (target.href.startsWith(url) || (target.protocol === "blob:" && target.origin === new URL(url).origin))
        return route.continue();
      failures.push(route.request().url());
      return route.abort();
    });
    await page.addInitScript(()=>{
      window.accessed = false;
      if (navigator.mediaDevices) navigator.mediaDevices.getUserMedia = () => {window.accessed = true;};
    });
    await page.goto(url);
    assert.equal(await page.locator("html").getAttribute("lang"),locale==="zh-CN"?"zh-CN":"en");
    for (const w of [width,320,390,475,768,900,1024,1280,1500,width]) {
      await page.setViewportSize({width:w,height:844});
      const boxes = await page.evaluate(()=>[".brand",".github",".actions",".intro h1",".phone",".audio-card",".switch",".package .button"].map(s=>{
        const rect = document.querySelector(s).getBoundingClientRect();
        return [s,rect.left,rect.right,rect.width];
      }));
      for (const [s,left,right,len] of boxes)
        assert(left>=-1 && right<=w+1 && len>0, "overflow at "+w+" "+s+" "+left+" "+right);
    }
    const mute = page.locator(".mute");
    await mute.click();
    assert.equal(await mute.getAttribute("aria-pressed"),"true");
    assert(await page.locator(".glass strong.off").isVisible());
    await mute.click();
    assert.equal(await mute.getAttribute("aria-pressed"),"false");
    assert.equal(await page.evaluate(()=>window.accessed),false);
    await page.locator(".demo-link").click();
    assert(await page.locator("dialog video").isVisible());
    assert((await page.locator("video").getAttribute("src")).endsWith("demo.mp4"));
    if (await page.evaluate(()=> !!document.querySelector("video").canPlayType('video/mp4; codecs="avc1.64001f"'))) {
      await page.waitForFunction(()=>document.querySelector("video").currentTime>0);
    }
    await page.locator("dialog button").click();
    await page.waitForFunction(()=>document.querySelector("video").paused);
    await page.locator(".actions a.button").click();
    assert.equal(new URL(page.url()).hash,"#setup");
    for (const [name,asset] of Object.entries(packages)) {
      const os = page.locator('[data-os="'+name+'"]');
      await os.click();
      assert.equal(await os.getAttribute("aria-pressed"),"true");
      const pkg = page.locator("article:visible");
      assert.equal(await pkg.count(),1);
      assert.equal(await pkg.locator("a.button").getAttribute("href"),base+asset);
      await page.locator("#screen").scrollIntoViewIfNeeded();
      const image = await page.locator("#screen").evaluate(async img=>{await img.decode();return img.src;});
      assert.equal(image,url+"media/"+name+(locale==="zh-CN"?".zh-CN.png":".png"));
      const guide=decodeURIComponent(await pkg.locator(".guide").getAttribute("href")).split("/blob/main/")[1];
      assert(guide && fs.existsSync(path.resolve(root,"..",guide)));
    }
    await page.locator("summary").last().click();
    assert(await page.locator("details[open] p").isVisible());
    await page.locator("#language").click();
    await page.waitForFunction(lang=>document.documentElement.lang===lang,locale==="zh-CN"?"en":"zh-CN");
    assert.equal(await page.locator("article:visible").getAttribute("id"),"linux-package");
    assert.deepEqual(failures,[]);
    console.log(engine.name(),locale,width,"PASS layout, local-only demo, all packages, guides, FAQ and language switch");
  } finally {await browser.close();}
}

(async()=>{
  await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
  const baseURL = "http://127.0.0.1:"+server.address().port+"/phone-mic/";
  try {
    await check(chromium,"zh-CN",390,baseURL);
    await check(webkit,"en-US",1280,baseURL);
  } finally {server.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
