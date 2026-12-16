"use strict";
// This worker's HTTP response has a connect-src policy for one LAN receiver.
// Only the browser connects. The main computer never sees the other PINs.
const target = new URL(self.location.href).searchParams.get("target");
const paths = ["pair","start","audio","alive","mute","resume","stop"];
self.onmessage = async ({data: {id, path, token, seq, body}}) => {
  if (!paths.includes(path)) return;
  const headers = {"X-Phone-Key":token};
  if (seq !== undefined) headers["X-Sequence"] = String(seq);
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 3000);
  try {
    const result = await fetch("https://" + target + "/output/" + path, {
      method:"POST", headers, body, signal:controller.signal,
      cache:"no-store", credentials:"omit", redirect:"error", referrerPolicy:"no-referrer"
    });
    const value = result.status === 200 ? await result.json() : null;
    self.postMessage({id, status:result.status, value});
  } catch {
    self.postMessage({id, status:0});
  } finally {
    clearTimeout(timeout);
  }
};
