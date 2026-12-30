import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { languages, missingPages, pathIn } from '../src/languages';
import { docRoutes } from '../src/nav';
import { handle } from '../src/main';

type Edges = { logo: number; button: number; left: number; right: number; before: number; after: number; ends: number; loose: boolean };

const read = (path: string) => readFileSync(join(import.meta.dir, '..', path), 'utf8');
const { collect } = JSON.parse(read('lighthouserc.json')).ci;
const post = read('build/client/sitemap.xml').match(/\/blog\/[^<]+/)![0];
const widths = [992, 1280, 1440, 1904, 2560];
const narrow = [320, 360, 390, 768];
const menu = { left: '#nd-sidebar a .icon', right: '#nd-toc, #nd-page' };
const landing = { left: '.system', right: '.system' };
const missing = { left: '.lost', right: '.lost' };
const centred = (left: string) => left === 'article.post' || left === '.blog-list';
const pages: Record<string, { left: string; right: string }> = {
  ...Object.fromEntries(languages.map((language) => [pathIn(language, '/'), landing])),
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
  const page = all('#nd-page')[0]?.getBoundingClientRect();
  return {
    loose: pane !== undefined && contents === undefined && page.left - pane > 1,
    logo: edge(all('.k-header .k-brand')[0], 'left'),
    button: all('.k-header .k-tools')[0].getBoundingClientRect().right,
    left: edge(all(${JSON.stringify(left)})[0], 'left'),
    right: all(${JSON.stringify(right)}).map((part) => edge(part, 'right')).reduce((a, b) => Math.max(a, b)),
    before: pane === undefined ? 0 : pane - all('#nd-sidebar a')[0].getBoundingClientRect().right,
    after,
    ends: contents === undefined || !next ? after : contents - edge(next, 'right'),
  };
})()`;

const crossed = `(() => {
  const drawn = (selector, text) => [...document.querySelectorAll(selector)].map((part) => ({ box: part.getBoundingClientRect(), text, drawn: true }));
  const words = [...drawn(':is(.bar, .look-lane) > .k-groove', 'a bar of the run'), ...drawn('.bar-end img', 'the flag'), ...drawn('.look-at img', 'the binoculars'), ...drawn('.k-header .logo', 'the logo')];
  const range = document.createRange();
  const texts = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let text; (text = texts.nextNode()); ) {
    const around = text.parentElement;
    if (!text.data.trim() || around.offsetWidth === 1 || around.closest('.k-hidden, .sr-only, [data-rows] thead') || !around.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue;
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

const outside = `(() => {
  const wide = document.documentElement.clientWidth;
  const parts = [...document.querySelectorAll('.k-header :is(a, button)')].filter((part) => part.getClientRects().length && part.getBoundingClientRect().right > wide);
  const page = document.documentElement.scrollWidth - wide;
  return [...(page > 0 ? ['the page, by ' + page + ' px'] : []), ...parts.map((part) => 'the control "' + (part.ariaLabel ?? part.textContent.trim()) + '" of the header')];
})()`;

const server = Bun.serve({ port: 0, fetch: handle });
const view = new Bun.WebView({ backend: { type: 'chrome', url: false, argv: collect.settings.chromeFlags.split(' ') } });
const inPage = async <T>(expression: string) => (await view.cdp<{ result: { value: T } }>('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true })).result.value;
const same = (a: number, b: number) => Math.abs(a - b) < 0.1;
const wrong: string[] = [];

const awake = `Object.keys(document.querySelector('.k-header button') ?? {}).some((key) => key.startsWith('__react'))`;
const whole = `[...document.querySelectorAll('[data-later] > *')].every((part) => part.style.contentVisibility === 'visible')`;
const still = `document.getAnimations().every((one) => one.timeline !== document.timeline || one.playState !== 'running')`;

async function open(url: string) {
  await view.cdp('Page.navigate', { url });
  const late = Date.now() + 60_000;
  while (!(await inPage<boolean>(`location.href === ${JSON.stringify(url)} && document.readyState === 'complete' && ${awake} && ${whole} && ${still}`))) {
    if (Date.now() > late) throw new Error(`${url} is not whole and still after a minute`);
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
    for (const height of left === landing.left ? [720, 900] : [900]) {
      await view.cdp('Emulation.setDeviceMetricsOverride', { width, height, mobile: false, deviceScaleFactor: 1 });
      const at = await inPage<Edges>(measure(left, right));
      const say = (what: string, a: number, b: number) => same(a, b) || wrong.push(`${path} at ${width}: ${what}, ${a.toFixed(1)} and ${b.toFixed(1)}`);
      if (centred(left)) say('the column does not stand in the middle of the frame', at.left - at.logo, at.button - at.right);
      else {
        say('the content does not begin under the logo', at.left, at.logo);
        if (!at.loose) say('the content does not end under the last button of the header', at.right, at.button);
      }
      if (at.loose) say('the column without contents does not stand in the middle of its pane', at.after, at.button - at.right);
      else {
        say('the divider of the menu has two different gaps', at.before, at.after);
        say('the text has two different gaps to the lines at its sides', at.after, at.ends);
      }
      for (const pair of await inPage<string[]>(crossed)) wrong.push(`${path} at ${width} by ${height}: one lies on the other, ${pair}`);
    }
  }
  for (const width of narrow) {
    await view.cdp('Emulation.setDeviceMetricsOverride', { width, height: 844, mobile: false, deviceScaleFactor: 1 });
    for (const part of await inPage<string[]>(outside)) wrong.push(`${path} at ${width}: wider than the window, ${part}`);
  }
}

for (const line of wrong) console.error(line);
console.log(`frame: ${Object.keys(pages).length} pages at ${[...narrow, ...widths].join(', ')} wide, ${wrong.length} problems`);
process.exit(wrong.length ? 1 : 0);
