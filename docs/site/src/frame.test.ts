import { Glob } from 'bun';
import { describe, expect, it } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { jobs } from './run';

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
  [...rules.find((rule) => rule.selector === ':root' && !rule.around)!.body.matchAll(/(--[\w-]+):\s*([^;]+);/g)].map(([, name, value]) => [name!, value!]),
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

describe('the frame of the site', () => {
  it('leaves space at both sides of every window', () => {
    const side = (window: number) => Math.round(pixels('var(--gutter)', window));
    expect([390, 768, 1280, 1440, 1904, 2560].map(side)).toEqual([17, 34, 56, 63, 280, 608]);
  });

  it('is never wider than 84rem', () => {
    const span = (window: number) => Math.round(pixels('var(--span)', window));
    expect([390, 1280, 1904, 3840].map(span)).toEqual([356, 1167, 1344, 1344]);
  });

  it('holds the header, the content and the footer of every kind of page', () => {
    const blocks = [
      '.site-header-inner',
      '.site-footer',
      '.hero-words',
      '.run',
      ':where(.landing main > section:not(.hero))',
      '.blog-head',
      '.blog-list',
      'article.post:not([id])',
      '.not-found',
    ];
    const kept = (block: string) => rules.some((rule) => rule.selector === block && /(margin|padding)[\w-]*:[^;]*var\(--gutter\)/.test(rule.body));
    expect(blocks.filter((block) => !kept(block))).toEqual([]);
  });

  it('holds the three panes of the docs, which stand on a grid of their own', () => {
    const docs = rules.filter((rule) => rule.selector === '#nd-notebook-layout').map((rule) => rule.body).join('\n');
    expect(docs).toContain('--fd-layout-width: calc(var(--frame) + var(--space-2))');
    expect(docs).toContain('padding-inline: calc(var(--side) - var(--space-2)) var(--side)');
  });

  it('gives the rows of the run their height before they arrive', () => {
    const drawn = rules.find((rule) => rule.selector === '.run-plot .rows' && !rule.around)!;
    expect(drawn.body).toContain(`grid-template-rows: repeat(${jobs.length}, `);
  });

  it('is left only on a phone', () => {
    const across = '#nd-notebook-layout > .site-header';
    const out = rules.filter((rule) => /var\(--(gutter|side)\) \* -1/.test(rule.body) && rule.selector !== across && !rule.around.includes('(max-width: 47.99rem)'));
    expect(out.map((rule) => `${rule.file} ${rule.selector}`)).toEqual([]);
  });
});
