import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { languages, missingPages, pathIn } from '../src/languages';
import { docRoutes } from '../src/nav';
import { handle } from '../src/main';

type Edges = { logo: number; button: number; left: number; right: number; before: number; after: number; ends: number };

const read = (path: string) => readFileSync(join(import.meta.dir, '..', path), 'utf8');
const { collect } = JSON.parse(read('lighthouserc.json')).ci;
const post = read('build/client/sitemap.xml').match(/\/blog\/[^<]+/)![0];
const widths = [992, 1280, 1440, 1904, 2560];
const narrow = [320, 360, 390, 768];
const menu = { left: '#nd-sidebar a svg', right: '#nd-toc, #nd-page' };
const run = { left: '.run', right: '.run' };
const missing = { left: '.not-found', right: '.not-found' };
const pages: Record<string, { left: string; right: string }> = {
  ...Object.fromEntries(languages.map((language) => [pathIn(language, '/'), run])),
  ...Object.fromEntries(languages.flatMap((language) => ['/docs', docRoutes.quickStart].map((path) => [pathIn(language, path), menu]))),
  '/docs/start/troubleshooting': menu,
  '/docs/guides/detectors-and-diagnosis': menu,
  '/docs/reference/api': menu,
  '/blog': { left: '.blog-list', right: '.blog-list' },
  [post]: { left: 'article.post', right: 'article.post' },
  ...Object.fromEntries(missingPages.map((path) => [path.replace('404', 'nowhere'), missing])),
};

const measure = (left: string, right: string) => `(() => {
  const all = (selector) => [...document.querySelectorAll(selector)].filter((part) => part.getClientRects().length);
  const edge = (part, side) => {
    const sign = side === 'left' ? 1 : -1;
    return part.getBoundingClientRect()[side] + sign * parseFloat(getComputedStyle(part)['padding-' + side]);
  };
  const pane = all('#nd-sidebar')[0]?.getBoundingClientRect().right;
  const contents = all('#nd-toc')[0]?.getBoundingClientRect().left;
  const next = all('#nd-page > :last-child > a.text-end')[0];
  const after = pane === undefined ? 0 : all('#nd-page h1')[0].getBoundingClientRect().left - pane;
  return {
    logo: edge(all('.site-header a svg')[0], 'left'),
    button: all('.site-header .btn').at(-1).getBoundingClientRect().right,
    left: edge(all(${JSON.stringify(left)})[0], 'left'),
    right: all(${JSON.stringify(right)}).map((part) => edge(part, 'right')).reduce((a, b) => Math.max(a, b)),
    before: pane === undefined ? 0 : pane - all('#nd-sidebar a')[0].getBoundingClientRect().right,
    after,
    ends: contents === undefined || !next ? after : contents - edge(next, 'right'),
  };
})()`;

const crossed = `(() => {
  const drawn = (selector, text) => [...document.querySelectorAll(selector)].map((part) => ({ box: part.getBoundingClientRect(), text, drawn: true }));
  const words = [...drawn('.run .row-bar i', 'a bar of the run'), ...drawn('.site-header .logo', 'the logo')];
  const range = document.createRange();
  const texts = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let text; (text = texts.nextNode()); ) {
    const around = text.parentElement;
    if (!text.data.trim() || around.offsetWidth === 1 || around.closest('.sr-only') || !around.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue;
    range.selectNodeContents(text);
    for (const box of range.getClientRects()) if (box.width > 1) words.push({ box, text: text.data.trim().slice(0, 40) });
  }
  words.sort((a, b) => a.box.top - b.box.top);
  const found = [];
  words.forEach(({ box, text, drawn }, index) => {
    for (const other of words.slice(index + 1)) {
      if (other.box.top >= box.bottom) break;
      if (drawn && other.drawn) continue;
      const wide = Math.min(box.right, other.box.right) - Math.max(box.left, other.box.left);
      const high = Math.min(box.bottom, other.box.bottom) - other.box.top;
      if (wide > 1 && high > 0.4 * Math.min(box.height, other.box.height)) found.push('"' + text + '" and "' + other.text + '"');
    }
  });
  return found;
})()`;

const near = `(() => {
  const words = [...document.querySelectorAll('.run-over :is(p, button)')].map((part) => part.getBoundingClientRect());
  return [...document.querySelectorAll('.run-plot .row-time')].filter((time) => {
    const box = time.getBoundingClientRect();
    return words.some((other) => other.width && other.top < box.bottom && other.bottom > box.top && other.left - box.right > -1 && other.left - box.right < 16);
  }).map((time) => time.textContent.trim());
})()`;

const unseen = `(() => [...document.querySelectorAll('.run-plot .row-time, .run-why')].filter((part) => getComputedStyle(part).opacity !== '1').map((part) => part.textContent.trim().slice(0, 40)))()`;

const outside = `(() => {
  const wide = document.documentElement.clientWidth;
  const parts = [...document.querySelectorAll('.site-header :is(a, button)')].filter((part) => part.getClientRects().length && part.getBoundingClientRect().right > wide);
  const page = document.documentElement.scrollWidth - wide;
  return [...(page > 0 ? ['the page, by ' + page + ' px'] : []), ...parts.map((part) => 'the control "' + (part.ariaLabel ?? part.textContent.trim()) + '" of the header')];
})()`;

const server = Bun.serve({ port: 0, fetch: handle });
const view = new Bun.WebView({ backend: { type: 'chrome', url: false, argv: collect.settings.chromeFlags.split(' ') } });
const inPage = async <T>(expression: string) => (await view.cdp<{ result: { value: T } }>('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true })).result.value;
const same = (a: number, b: number) => Math.abs(a - b) < 0.1;
const wrong: string[] = [];

const awake = `Object.keys(document.querySelector('.site-header button') ?? {}).some((key) => key.startsWith('__react'))`;
const whole = `[...document.querySelectorAll('[data-later] > *')].every((part) => part.style.contentVisibility === 'visible')`;

async function open(url: string) {
  await view.cdp('Page.navigate', { url });
  const late = Date.now() + 60_000;
  while (!(await inPage<boolean>(`location.href === ${JSON.stringify(url)} && document.readyState === 'complete' && ${awake} && ${whole}`))) {
    if (Date.now() > late) throw new Error(`${url} is not whole after a minute`);
    await Bun.sleep(50);
  }
  await inPage('new Promise((done) => requestAnimationFrame(() => setTimeout(done, 100)))');
  return inPage<string[]>('failures');
}

const watch = `const failures = [];
addEventListener('error', ({ message }) => failures.push('an error, ' + message));
addEventListener('DOMContentLoaded', () => {
  const again = () => failures.push('the class of the root is written again, which makes the browser style every part of the page twice');
  new MutationObserver(again).observe(document.documentElement, { attributeFilter: ['class'] });
});`;

await view.navigate('about:blank');
await view.cdp('Page.addScriptToEvaluateOnNewDocument', { source: watch });
for (const [path, { left, right }] of Object.entries(pages)) {
  for (const failure of await open(new URL(path, server.url).href)) wrong.push(`${path}: while React takes the page over, ${failure}`);
  for (const width of widths) {
    for (const height of left === run.left ? [720, 900] : [900]) {
      await view.cdp('Emulation.setDeviceMetricsOverride', { width, height, mobile: false, deviceScaleFactor: 1 });
      const at = await inPage<Edges>(measure(left, right));
      const say = (what: string, a: number, b: number) => same(a, b) || wrong.push(`${path} at ${width}: ${what}, ${a.toFixed(1)} and ${b.toFixed(1)}`);
      say('the content does not begin under the logo', at.left, at.logo);
      say('the content does not end under the last button of the header', at.right, at.button);
      say('the divider of the menu has two different gaps', at.before, at.after);
      say('the text has two different gaps to the lines at its sides', at.after, at.ends);
      for (const pair of await inPage<string[]>(crossed)) wrong.push(`${path} at ${width} by ${height}: one lies on the other, ${pair}`);
      for (const time of await inPage<string[]>(near)) wrong.push(`${path} at ${width} by ${height}: less than 16 px between a sentence and the time of a bar, ${time}`);
    }
  }
  for (const width of narrow) {
    await view.cdp('Emulation.setDeviceMetricsOverride', { width, height: 844, mobile: false, deviceScaleFactor: 1 });
    for (const part of await inPage<string[]>(outside)) wrong.push(`${path} at ${width}: wider than the window, ${part}`);
  }
}

await view.cdp('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
await view.cdp('Emulation.setDeviceMetricsOverride', { width: 1440, height: 900, mobile: false, deviceScaleFactor: 1 });
for (const language of languages) {
  const path = pathIn(language, '/');
  await open(new URL(path, server.url).href);
  for (const part of await inPage<string[]>(unseen)) wrong.push(`${path}: with reduced motion the run does not show its end at once, "${part}" is missing`);
}

for (const line of wrong) console.error(line);
console.log(`frame: ${Object.keys(pages).length} pages at ${[...narrow, ...widths].join(', ')} wide, ${wrong.length} problems`);
process.exit(wrong.length ? 1 : 0);
