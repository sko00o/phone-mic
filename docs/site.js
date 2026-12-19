"use strict";
const one = s => document.querySelector(s);
const all = s => document.querySelectorAll(s);
const query = new URLSearchParams(location.search);
const english = query.has("lang") ? query.get("lang") === "en" : !/^zh/i.test(navigator.language);
const isPhone = /Android|iPhone|iPad|iPod/i.test(navigator.userAgent) ||
  (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
const autoOS = !isPhone && /Win/.test(navigator.platform) ? "windows" :
  !isPhone && /Linux/.test(navigator.platform) ? "linux" : "mac";

if (english) {
  document.documentElement.lang = "en";
  document.title = "Phone Mic · Your phone as a wireless microphone";
  all("[data-en]").forEach(node => { node.textContent = node.dataset.en; });
  all("[data-path]").forEach(node => {
    node.href = "https://github.com/sko00o/phone-mic/blob/main/" + node.dataset.path;
  });
  one("#language").textContent = "中文";
  one("#language").lang = one("#language").hreflang = "zh-CN";
  one("video").poster = "media/preview.png";
  one("#demo button").setAttribute("aria-label", "Close");
  one(".switch").setAttribute("aria-label", "Operating system");
  one(".mute").setAttribute("aria-label", "Mute the demo");
}
document.documentElement.classList.add("interactive");

function chooseOS(os) {
  const button = one('[data-os="' + os + '"]');
  if (!button) return;
  all("[data-os]").forEach(b => b.setAttribute("aria-pressed", String(b === button)));
  all(".package article").forEach(p => { p.hidden = p.id !== os + "-package"; });
  const screen = one("#screen");
  screen.src = "media/" + os + (english ? ".png" : ".zh-CN.png");
  screen.alt = button.textContent.trim() + (english ? " receiver preview" : " 接收窗口示例");
  one("#language").href = "?lang=" + (english ? "zh" : "en") + "&os=" + os + location.hash;
}
const selected = () => one('[data-os][aria-pressed="true"]').dataset.os;
chooseOS(["mac", "windows", "linux"].includes(query.get("os")) ? query.get("os") : autoOS);
for (const b of all("[data-os]")) b.addEventListener("click", () => chooseOS(b.dataset.os));
window.addEventListener("hashchange", () => chooseOS(selected()));

const video = one("video"), dialog = one("#demo");
one(".demo-link").addEventListener("click", event => {
  if (!dialog.showModal) return;
  event.preventDefault();
  dialog.showModal();
  video.currentTime = 0;
  video.play().catch(() => {}); // Native controls remain available if playback requires another gesture.
});
dialog.addEventListener("close", () => video.pause());
dialog.addEventListener("click", event => {
  const box = dialog.getBoundingClientRect();
  if (event.clientX < box.left || event.clientX > box.right ||
      event.clientY < box.top || event.clientY > box.bottom) dialog.close();
});

// All artwork is local. The mock phone animates generated bars, never audio.
for (let i = 0; i < 39; i++) {
  const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
  path.setAttribute("d", "M -8 314 C 149 " + (348 - 5 * i) + " 187 " + (66 + i * 8) +
    " 355 267 S 590 " + (488 - i * 8) + " 739 " + (177 + i * 4));
  one(".contours").appendChild(path);
}
for (let i = 0; i < 51; i++) {
  const bar = document.createElement("i");
  const h = (0.45 + Math.sin(i * .64) ** 2) * (.4 + Math.sin(i * .2) ** 2);
  bar.style.height = (7 + h * 43) + "%";
  bar.style.animationDelay = (-i * .087) + "s";
  one(".wave").appendChild(bar);
}
for (let i = 0; i < 32; i++) {
  const bar = document.createElement("i");
  if (i >= 19 && i < 28) {
    bar.style.animationDelay = (i - 19) * .053 + "s";
    bar.className = "pulse";
  }
  one(".meter").appendChild(bar);
}
one(".mute").addEventListener("click", event => {
  const muted = one("#sample").classList.toggle("muted");
  event.currentTarget.setAttribute("aria-pressed", String(muted));
});
