import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { languages, pathIn } from '../src/languages';
import { handle } from '../src/main';

type Shift = { value: number; parts: string[] };
type Arrival = { page: Buffer; send: ReadableStreamDefaultController<Uint8Array> };

const read = (path: string) => readFileSync(join(import.meta.dir, '..', path), 'utf8');
const { collect, assert } = JSON.parse(read('lighthouserc.json')).ci;
const limit: number = assert.assertions['cumulative-layout-shift'][1].maxNumericValue;
const measured: string[] = collect.url.map((url: string) => new URL(url).pathname);
const post = read('build/client/sitemap.xml').match(/\/blog\/[^<]+/)![0];
const wide = ['/docs/start/troubleshooting', '/docs/guides/data-sources', '/docs/nowhere'];
const screens = [{ width: 1350, height: 940, mobile: false }, { width: 412, height: 823, mobile: true }];
const piece = 2048;

const watch = `globalThis.moved = [];
const name = (node) => (node?.id ? '#' + node.id : [node?.nodeName.toLowerCase(), ...(node?.classList ?? [])].slice(0, 3).join('.'));
const place = ({ x, y, width }) => Math.round(x) + ',' + Math.round(y) + ' (' + Math.round(width) + ' wide)';
new PerformanceObserver((list) => {
  for (const { value, sources } of list.getEntries()) {
    moved.push({ value, parts: sources.map((part) => name(part.node) + ' from ' + place(part.previousRect) + ' to ' + place(part.currentRect)) });
  }
}).observe({ type: 'layout-shift', buffered: true });`;
const painted = 'new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)))';
const settled = `new Promise((done) => {
  const wait = () => setTimeout(() => done(moved), 500);
  if (document.readyState === 'complete') wait();
  else addEventListener('load', wait);
})`;

let next: { path: string; arrive: (arrival: Arrival) => void } | undefined;
const server = Bun.serve({
  port: 0,
  idleTimeout: 60,
  async fetch(request) {
    const answer = await handle(new Request(request.url));
    if (new URL(request.url).pathname !== next?.path) return answer;
    const { arrive } = next;
    next = undefined;
    const page = Buffer.from(await answer.arrayBuffer());
    return new Response(new ReadableStream<Uint8Array>({ start: (send) => arrive({ page, send }) }), { status: answer.status, headers: answer.headers });
  },
});

const view = new Bun.WebView({ backend: { type: 'chrome', url: false, argv: collect.settings.chromeFlags.split(' ') } });
const inPage = async <T>(expression: string) =>
  (await view.cdp<{ result: { value: T } }>('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true })).result.value;
await view.navigate('about:blank');
await view.cdp('Page.addScriptToEvaluateOnNewDocument', { source: watch });
await view.cdp('Network.enable');
await view.cdp('Network.setCacheDisabled', { cacheDisabled: true });

let failed = false;
for (const path of [...measured, ...languages.slice(1).map((language) => pathIn(language, '/')), ...wide, '/blog', post]) {
  for (const screen of screens) {
    await view.cdp('Emulation.setDeviceMetricsOverride', { ...screen, deviceScaleFactor: 1 });
    const arrival = new Promise<Arrival>((arrive) => (next = { path, arrive }));
    const opened = view.cdp('Page.navigate', { url: new URL(path, server.url).href });
    const { page, send } = await arrival;
    for (let from = 0, to = page.indexOf('<body') + piece; from < page.length; from = to, to += piece) {
      send.enqueue(page.subarray(from, to));
      await opened;
      await inPage(painted);
    }
    send.close();
    const moved = await inPage<Shift[]>(settled);
    const total = moved.reduce((sum, { value }) => sum + value, 0);
    console.log(`shift: ${path} ${screen.width} wide ${total.toFixed(4)} of ${limit}`);
    if (total <= limit) continue;
    failed = true;
    console.error(`${path} moves on a screen ${screen.width} wide while it arrives:`);
    for (const { value, parts } of moved) console.error(`  ${value.toFixed(4)} ${parts.join('; ')}`);
  }
}
process.exit(failed ? 1 : 0);
