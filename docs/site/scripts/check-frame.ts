import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { languages, pathIn } from '../src/languages';
import { handle } from '../src/main';

type Edges = { logo: number; button: number; left: number; right: number; before: number; after: number };

const read = (path: string) => readFileSync(join(import.meta.dir, '..', path), 'utf8');
const { collect } = JSON.parse(read('lighthouserc.json')).ci;
const post = read('build/client/sitemap.xml').match(/\/blog\/[^<]+/)![0];
const widths = [992, 1280, 1440, 1904, 2560];
const menu = { left: '#nd-sidebar a svg', right: '#nd-toc, #nd-page' };
const run = { left: '.run', right: '.run' };
const pages: Record<string, { left: string; right: string }> = {
  ...Object.fromEntries(languages.map((language) => [pathIn(language, '/'), run])),
  '/docs': menu,
  '/docs/start/troubleshooting': menu,
  '/docs/guides/detectors-and-diagnosis': menu,
  '/docs/reference/api': menu,
  '/blog': { left: '.blog-list', right: '.blog-list' },
  [post]: { left: 'article.post', right: 'article.post' },
};

const measure = (left: string, right: string) => `(() => {
  const all = (selector) => [...document.querySelectorAll(selector)].filter((part) => part.getClientRects().length);
  const edge = (part, side) => {
    const sign = side === 'left' ? 1 : -1;
    return part.getBoundingClientRect()[side] + sign * parseFloat(getComputedStyle(part)['padding-' + side]);
  };
  const pane = all('#nd-sidebar')[0]?.getBoundingClientRect().right;
  return {
    logo: edge(all('.site-header a svg')[0], 'left'),
    button: all('.site-header .btn').at(-1).getBoundingClientRect().right,
    left: edge(all(${JSON.stringify(left)})[0], 'left'),
    right: all(${JSON.stringify(right)}).map((part) => edge(part, 'right')).reduce((a, b) => Math.max(a, b)),
    before: pane === undefined ? 0 : pane - all('#nd-sidebar a')[0].getBoundingClientRect().right,
    after: pane === undefined ? 0 : all('#nd-page h1')[0].getBoundingClientRect().left - pane,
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

const server = Bun.serve({ port: 0, fetch: handle });
const view = new Bun.WebView({ backend: { type: 'chrome', url: false, argv: collect.settings.chromeFlags.split(' ') } });
const inPage = async <T>(expression: string) => (await view.cdp<{ result: { value: T } }>('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true })).result.value;
const same = (a: number, b: number) => Math.abs(a - b) < 0.1;
const wrong: string[] = [];

async function open(url: string) {
  await view.cdp('Page.navigate', { url });
  while (!(await inPage<boolean>(`location.href === ${JSON.stringify(url)} && document.readyState === 'complete'`))) await Bun.sleep(50);
}

await view.navigate('about:blank');
for (const [path, { left, right }] of Object.entries(pages)) {
  await open(new URL(path, server.url).href);
  for (const width of widths) {
    for (const height of left === run.left ? [720, 900] : [900]) {
      await view.cdp('Emulation.setDeviceMetricsOverride', { width, height, mobile: false, deviceScaleFactor: 1 });
      const at = await inPage<Edges>(measure(left, right));
      const say = (what: string, a: number, b: number) => same(a, b) || wrong.push(`${path} at ${width}: ${what}, ${a.toFixed(1)} and ${b.toFixed(1)}`);
      say('the content does not begin under the logo', at.left, at.logo);
      say('the content does not end under the last button of the header', at.right, at.button);
      say('the divider of the menu has two different gaps', at.before, at.after);
      for (const pair of await inPage<string[]>(crossed)) wrong.push(`${path} at ${width} by ${height}: one lies on the other, ${pair}`);
    }
  }
}

for (const line of wrong) console.error(line);
console.log(`frame: ${Object.keys(pages).length} pages at ${widths.join(', ')} wide, ${wrong.length} problems`);
process.exit(wrong.length ? 1 : 0);
