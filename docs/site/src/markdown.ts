import { repoBlob } from './site';

/** Edit Markdown one line at a time, leaving fenced code untouched. */
export function outsideFences(text: string, edit: (line: string) => string): string {
  const out: string[] = [];
  let fence = false;
  for (const line of text.split('\n')) {
    if (/^\s*(```|~~~)/.test(line)) {
      fence = !fence;
      out.push(line);
      continue;
    }
    out.push(fence ? line : edit(line));
  }
  return out.join('\n');
}

function outsideCode(text: string, edit: (chunk: string) => string): string {
  return outsideFences(text, (line) => line.split(/(`+[^`]*`+)/).map((part, i) => (i % 2 ? part : edit(part))).join(''));
}

/** Escapes the characters MDX reads as JSX or expressions, outside code. */
export function escapeMdx(text: string): string {
  return outsideCode(text, (chunk) => chunk.replace(/[{}<>]/g, (c) => `\\${c}`));
}

/** Escapes the pipes inside inline code on table rows, where an unescaped pipe would split the cell. */
export function escapeTablePipes(text: string): string {
  return outsideFences(text, (line) => {
    if (!/^\s*\|/.test(line)) return line;
    return line.split(/(`+[^`]*`+)/).map((part, i) => (i % 2 ? part.replace(/(?<!\\)\|/g, '\\|') : part)).join('');
  });
}

/** Drops lines that are only an HTML comment, which MDX cannot hold. */
export function stripComments(text: string): string {
  return text.replace(/^<!--.*-->(\n|$)/gm, '');
}

/** Drops the first level-one heading line. */
export function stripTitle(text: string): string {
  return text.replace(/^# [^\n]*\n+/, '');
}

/** The text of the first level-one heading, or an empty string. */
export function titleOf(text: string): string {
  return /^# (.+)$/m.exec(text)?.[1]?.trim() ?? '';
}

/** Cuts a document at headings of one level: heading text to the section with its heading; "" is what comes before the first. */
export function sections(text: string, level: number): Map<string, string> {
  const map = new Map<string, string>();
  const mark = `${'#'.repeat(level)} `;
  let name = '';
  let current: string[] = [];
  let fence = false;
  const flush = () => map.set(name, current.join('\n').trim());
  for (const line of stripTitle(text).split('\n')) {
    if (/^\s*(```|~~~)/.test(line)) fence = !fence;
    if (!fence && line.startsWith(mark)) {
      flush();
      name = line.slice(mark.length).trim();
      current = [];
    }
    current.push(line);
  }
  flush();
  return map;
}

/** The part of a translation that stands where a named part stands in its original. */
export function counterpart(original: string, translation: string, level: number, name: string): string | undefined {
  const place = [...sections(original, level).keys()].indexOf(name);
  return place < 0 ? undefined : [...sections(translation, level).values()][place];
}

/** The first prose paragraph as plain text, shortened to a search-result description. */
export function describe(text: string, limit = 158): string {
  const body = stripTitle(text);
  let fence = false;
  for (const block of body.split(/\n{2,}/)) {
    for (const line of block.split('\n')) if (/^\s*(```|~~~)/.test(line)) fence = !fence;
    const plain = block.trim();
    if (fence || !plain || /^(#|[-*|>]|\d+\.|```|!\[)/.test(plain)) continue;
    const flat = plain
      .replace(/!\[[^\]]*\]\([^)]*\)/g, '')
      .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
      .replace(/[`*_]/g, '')
      .replace(/\s+/g, ' ')
      .trim();
    if (flat.length <= limit) return flat;
    const cut = flat.slice(0, limit);
    const stop = Math.max(cut.lastIndexOf('. '), cut.lastIndexOf('; '));
    return stop > 60 ? cut.slice(0, stop + 1) : `${cut.slice(0, cut.lastIndexOf(' '))}.`;
  }
  return '';
}

/** The description that a document carries in a comment under its title, where GitHub does not show it. */
export const descriptionOf = (text: string): string | undefined => /^<!-- description: (.+) -->$/m.exec(text)?.[1];

export type Registry = Map<string, string>;

const served = 'docs/site/public/';
const targetOf = (path: string, from: string): string => decodeURI(new URL(path, `file:///${from}`).pathname.slice(1));

/** Maps a link written in a repository file to its page on the site, to a file the site serves, or to the file on GitHub. */
export function siteLink(href: string, from: string, registry: Registry): string {
  if (/^([a-z][a-z0-9+.-]*:|#|\/)/i.test(href)) return href;
  const [path, anchor] = href.split('#') as [string, string | undefined];
  const target = targetOf(path, from);
  const route = registry.get(target);
  if (route) return anchor ? `${route}#${anchor}` : route;
  if (target.startsWith(served)) return `/${target.slice(served.length)}`;
  return `${repoBlob}${target}${anchor ? `#${anchor}` : ''}`;
}

/** Rewrites every Markdown link target outside code. */
export function rewriteLinks(text: string, from: string, registry: Registry): string {
  return outsideCode(text, (chunk) => chunk.replace(/(?<!!)\]\(([^)\s]+)\)/g, (_, href: string) => `](${siteLink(href, from, registry)})`));
}

/** Calls a link by the title of its page where the text is the name of the file, which nobody sees on the site. */
export function nameLinks(text: string, from: string, titles: ReadonlyMap<string, string>): string {
  return outsideFences(text, (line) =>
    line.replace(/(?<![!`]|^#.*)\[(`?)((?:[\w.-]+\/)*[\w.-]+\.(?:md|json))\1\]\(([^)\s]+)\)/g, (all, _, name: string, href: string) => {
      const title = titles.get(targetOf(href.split('#')[0]!, from));
      return title ? `[${title}](${href})` : all;
    }),
  );
}

/** Removes images whose file does not exist yet, and the line they sat on. */
export function dropMissingImages(text: string, from: string, exists: (repoPath: string) => boolean): string {
  return outsideFences(text, (line) => {
    const match = /^!\[[^\]]*\]\(([^)\s]+)\)\s*$/.exec(line);
    if (!match) return line;
    const target = targetOf(match[1]!, from);
    return exists(target) ? line : '';
  });
}

const heading = /^#{2,6} (.+)$/;

/** Every heading below the title, without the ones in code. */
export function headingsOf(text: string): string[] {
  const found: string[] = [];
  outsideFences(text, (line) => {
    const name = heading.exec(line)?.[1];
    if (name) found.push(name.trim());
    return line;
  });
  return found;
}

/** Gives each heading of a translation the address of the same heading in the original, so that a link to a place in a page works in every language. */
export function withAnchors(text: string, anchors: readonly string[]): string {
  let next = 0;
  return outsideFences(text, (line) => (heading.test(line) ? `${line} [#${anchors[next++]}]` : line));
}
