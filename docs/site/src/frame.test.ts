import { Glob } from 'bun';
import { describe, expect, it } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

type Rule = { file: string; around: string; selector: string; body: string };

const app = join(import.meta.dir, '../app');
const files = [...new Glob('**/*.css').scanSync(app)].map((file) => ({ file, css: readFileSync(join(app, file), 'utf8') }));

function rulesOf(file: string, css: string, around = ''): Rule[] {
  const rules: Rule[] = [];
  for (let from = 0; ; ) {
    const open = css.indexOf('{', from);
    if (open < 0) return rules;
    let close = open + 1;
    for (let depth = 1; depth > 0; close++) depth += css[close] === '{' ? 1 : css[close] === '}' ? -1 : 0;
    const selector = css.slice(from, open).split(';').at(-1)!.trim();
    const body = css.slice(open + 1, close - 1);
    if (/^@(media|supports|container)/.test(selector)) rules.push(...rulesOf(file, body, `${around} ${selector}`.trim()));
    else rules.push({ file, around, selector, body });
    from = close;
  }
}

const rules = files.flatMap(({ file, css }) => rulesOf(file, css));
const tokens = Object.fromEntries(
  [...rules.find((rule) => rule.file === 'kit/styles/tokens.css' && rule.selector === ':root')!.body.matchAll(/(--[\w-]+):\s*([^;]+);/g)].map(([, name, value]) => [name!, value!]),
);

function pixels(text: string, window: number): number {
  let flat = text;
  while (flat.includes('var(')) flat = flat.replace(/var\((--[\w-]+)\)/g, (_, name: string) => `(${tokens[name]})`);
  flat = flat.replace(/([\d.]+)rem/g, (_, n: string) => String(Number(n) * 16)).replace(/([\d.]+)(vw|%)/g, (_, n: string) => String((Number(n) * window) / 100));
  const parts = flat.match(/[\d.]+|[a-z]+|[-+*/(),]/g) ?? [];
  const list = (): number[] => {
    const all = [sum()];
    while (parts[0] === ',') all.push((parts.shift(), sum()));
    parts.shift();
    return all;
  };
  const atom = (): number => {
    const part = parts.shift()!;
    if (part === '(') return list()[0]!;
    if (!/^[a-z]/.test(part)) return Number(part);
    parts.shift();
    const all = list();
    if (part === 'clamp') return Math.max(all[0]!, Math.min(all[1]!, all[2]!));
    return part === 'max' ? Math.max(...all) : part === 'min' ? Math.min(...all) : all[0]!;
  };
  const product = (): number => {
    let total = atom();
    while (parts[0] === '*' || parts[0] === '/') total = parts.shift() === '*' ? total * atom() : total / atom();
    return total;
  };
  const sum = (): number => {
    let total = product();
    while (parts[0] === '+' || parts[0] === '-') total = parts.shift() === '+' ? total + product() : total - product();
    return total;
  };
  return sum();
}

const bodies = (selector: string) => rules.filter((rule) => rule.selector === selector).map((rule) => rule.body).join('\n');

describe('the frame of the site', () => {
  const span = (window: number) => pixels('min(100% - 2 * var(--side), var(--frame))', window);

  it('leaves space at both sides of every window', () => {
    expect([390, 768, 1280, 1440, 1904, 2560].map((window) => Math.round((window - span(window)) / 2))).toEqual([17, 34, 56, 63, 280, 608]);
  });

  it('is never wider than 84rem', () => {
    expect([390, 1280, 1904, 3840].map((window) => Math.round(span(window)))).toEqual([356, 1167, 1344, 1344]);
  });

  it('holds the header, the content and the footer of every kind of page', () => {
    const blocks = ['.k-page,\n.k-wide', '.k-header-row'];
    const kept = (block: string) => bodies(block).includes('width: min(100% - 2 * var(--side), var(--frame))');
    expect(blocks.filter((block) => !kept(block))).toEqual([]);
    const own = rules.filter((rule) => !rule.file.startsWith('kit/') && /var\(--(side|frame)\)/.test(rule.body));
    expect(own.map((rule) => `${rule.file} ${rule.selector}`)).toEqual(['landing.css [data-later]:not(:has(:target)) > section:not(.hero, .system)', 'routes/blog.css article.post']);
  });

  it('holds every part of the landing page, the blog, the missing page and the footer', () => {
    const blocks = {
      'components/hero.tsx': 'className="hero k-wide"',
      'components/system.tsx': 'className="k-wide system"',
      'components/first-change.tsx': 'className="k-wide first-change"',
      'components/broke.tsx': 'className="k-wide broke"',
      'components/works-with.tsx': 'className="k-wide works-with"',
      'components/enterprise.tsx': 'className="k-wide k-part security"',
      'components/faq.tsx': 'className="k-wide faq"',
      'components/close.tsx': 'className="k-wide close"',
      'routes/blog.tsx': 'className="k-page blog"',
      'routes/not-found.tsx': 'className="k-wide lost"',
      'kit/footer.tsx': 'className="k-wide"',
    };
    expect(Object.entries(blocks).filter(([file, held]) => !readFileSync(join(app, file), 'utf8').includes(held)).map(([file]) => file)).toEqual([]);
  });

  it('is left only on a phone', () => {
    const out = rules.filter((rule) => !rule.file.startsWith('kit/') && /var\(--side\) \* -1|-1 \* var\(--side\)/.test(rule.body) && !/max-width|width </.test(rule.around));
    expect(out.map((rule) => `${rule.file} ${rule.selector}`)).toEqual([]);
  });

  it('holds the three panes of the docs, which stand on a grid of their own', () => {
    const docs = bodies('#nd-notebook-layout');
    expect(docs).toContain('--fd-layout-width: calc(var(--frame) + var(--gap-3))');
    expect(docs).toContain('padding-inline: calc(var(--side) - var(--gap-3)) var(--side)');
  });
});
