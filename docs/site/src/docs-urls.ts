import { globSync } from 'node:fs';
import { join } from 'node:path';

/** The route of every page generated under content/docs. */
export function docsUrls(root: string): string[] {
  return globSync('**/*.mdx', { cwd: join(root, 'content/docs') })
    .map((file) => file.replaceAll('\\', '/').replace(/\.mdx$/, '').replace(/(^|\/)index$/, ''))
    .map((slug) => (slug ? `/docs/${slug}` : '/docs'))
    .sort();
}
