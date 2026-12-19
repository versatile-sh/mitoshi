import { globSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

export type Post = { slug: string; url: string; title: string; description: string; date: string; author: string };

const field = /^(\w+): (".*")$/;

/** Reads the frontmatter of one post: only the quoted string fields title, description, date and author. */
export function readPost(slug: string, text: string): Post {
  const head = /^---\n([\s\S]*?)\n---/.exec(text)?.[1];
  if (!head) throw new Error(`blog/${slug}: missing frontmatter`);
  const values: Record<string, string> = {};
  for (const line of head.split('\n')) {
    const match = field.exec(line);
    if (match) values[match[1]!] = JSON.parse(match[2]!) as string;
  }
  for (const key of ['title', 'description', 'date', 'author']) if (!values[key]) throw new Error(`blog/${slug}: missing ${key}`);
  if (Number.isNaN(Date.parse(values.date!))) throw new Error(`blog/${slug}: date is not a date`);
  return { slug, url: `/blog/${slug}`, title: values.title!, description: values.description!, date: values.date!, author: values.author! };
}

/** Every post of content/blog, newest first. */
export function readPosts(root: string): Post[] {
  const dir = join(root, 'content/blog');
  return globSync('*.mdx', { cwd: dir })
    .map((file) => readPost(file.replace(/\.mdx$/, ''), readFileSync(join(dir, file), 'utf8')))
    .sort((a, b) => b.date.localeCompare(a.date));
}
