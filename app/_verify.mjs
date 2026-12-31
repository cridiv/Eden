import fs from 'node:fs';
const ver = await (await fetch('http://127.0.0.1:9224/json')).json();
const page = ver.find(t => t.type === 'page');
const ws = new WebSocket(page.webSocketDebuggerUrl);
let id = 0; const pending = new Map(); const events = [];
ws.onmessage = (e) => { const m = JSON.parse(e.data); if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); } else if (m.method) events.push(m); };
await new Promise(r => ws.onopen = r);
const send = (method, params = {}) => new Promise(res => { const i = ++id; pending.set(i, res); ws.send(JSON.stringify({ id: i, method, params })); });
await send('Runtime.enable'); await send('Log.enable');
const sleep = (ms) => new Promise(r => setTimeout(r, ms));

async function run(width, height, mobile, tag) {
  await send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile });
  await send('Page.navigate', { url: 'http://localhost:3012/' });
  await sleep(3500);
  await send('Runtime.evaluate', { awaitPromise: true, expression: `(async () => { const h = document.documentElement.scrollHeight; for (let y = 0; y < h; y += 600) { window.scrollTo(0, y); await new Promise(r => setTimeout(r, 80)); } window.scrollTo(0, 0); await new Promise(r => setTimeout(r, 400)); return true; })()` });
  const info = await send('Runtime.evaluate', { returnByValue: true, expression: `(() => {
    const vw = innerWidth;
    const offenders = [];
    for (const el of document.querySelectorAll('body *')) {
      const r = el.getBoundingClientRect();
      if (r.width === 0 || r.height === 0) continue;
      if (r.right > vw + 0.5 || r.left < -0.5) {
        const cls = (el.className && el.className.baseVal !== undefined ? el.className.baseVal : el.className || '').toString();
        offenders.push({ tag: el.tagName, cls: cls.slice(0, 60), left: Math.round(r.left), right: Math.round(r.right) });
      }
    }
    return JSON.stringify({
      vw, sw: document.documentElement.scrollWidth, sh: document.documentElement.scrollHeight,
      sections: [...document.querySelectorAll('main > section, main > footer')].map(s => ({ id: s.id || s.tagName.toLowerCase(), h: Math.round(s.getBoundingClientRect().height) })),
      imgs: [...document.querySelectorAll('img')].map(i => ({ src: (i.currentSrc || i.src).split('?')[0].replace(location.origin, ''), ok: i.complete && i.naturalWidth > 0 })),
      offenders: offenders.slice(0, 8),
    });
  })()` });
  console.log(tag, info.result?.result?.value);
  const shot = await send('Page.captureScreenshot', { format: 'png', captureBeyondViewport: true });
  if (shot.result?.data) fs.writeFileSync(`_full-${tag}.png`, Buffer.from(shot.result.data, 'base64'));
}

await run(1440, 900, false, 'desktop');
await run(390, 844, true, 'mobile');
console.log('errors:', events.filter(e => e.method === 'Runtime.exceptionThrown' || (e.method === 'Log.entryAdded' && e.params.entry.level === 'error')).map(e => JSON.stringify(e.params).slice(0, 260)));
process.exit(0);
