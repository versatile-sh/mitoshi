import { Glob } from 'bun';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { languages, pathIn, type Language } from './languages';

export type Page = { slug: string; url: string; title: string; description: string; updated: string; body: string };

const field = (front: string, key: string): string => {
  const line = front.split('\n').find((l) => l.startsWith(`${key}:`));
  if (!line) return '';
  const value = line.slice(key.length + 1).trim();
  return value.startsWith('"') ? (JSON.parse(value) as string) : value;
};

/** Reads every generated docs page of a folder with its address in a language, title, description and Markdown body. */
export function readPages(root: string, language: Language = languages[0]): Page[] {
  const pages: Page[] = [];
  for (const file of [...new Glob('**/*.mdx').scanSync(root)].sort()) {
    const text = readFileSync(join(root, file), 'utf8');
    const fm = /^---\n([\s\S]*?)\n---\n?/.exec(text);
    const slug = file.replace(/\.mdx$/, '').replace(/(^|\/)index$/, '');
    const body = text.slice(fm?.[0].length ?? 0).replace(/\\([{}<>])/g, '$1').trim();
    pages.push({ slug, url: pathIn(language, `/docs${slug ? `/${slug}` : ''}`), title: field(fm?.[1] ?? '', 'title'), description: field(fm?.[1] ?? '', 'description'), updated: field(fm?.[1] ?? '', 'updated'), body });
  }
  return pages;
}

/** The page as one Markdown document: title, description, body. */
export function markdown(page: Page): string {
  return `# ${page.title}\n\n> ${page.description}\n\n${page.body.replace(/<StartCards \/>/g, '')}\n`;
}
