import type { SlimNode } from '../app/lib/slim-tree';
import { pathIn, type Language } from './languages';
import { routeOf, type Group } from './nav';

const front = (page: string, key: string): string => {
  const found = new RegExp(`^${key}: "?([^"\\n]+)"?$`, 'm').exec(page);
  if (!found) throw new Error(`the first page of the docs has no ${key}`);
  return found[1]!;
};

const page = (path: string, name: string, icon: string, url: string) => ({ $id: `${path}.mdx`, type: 'page', name, icon, url });

/** The page tree of the docs as plain JSON, for one file that every page of the site shares instead of carrying the whole tree in its HTML. */
export function docsTree(groups: readonly Group[], titles: ReadonlyMap<string, string>, home: string) {
  return {
    type: 'root',
    $id: 'root',
    name: 'Docs',
    children: [
      page('index', front(home, 'title'), front(home, 'icon'), '/docs'),
      ...groups.map((group) => ({
        type: 'folder',
        name: group.title,
        defaultOpen: group.open ?? false,
        children: group.entries.map((entry) => page(`${group.id}/${entry.slug}`, titles.get(routeOf(group, entry)) ?? entry.slug, entry.icon, routeOf(group, entry))),
        $id: group.id,
        icon: group.icon,
      })),
    ],
  };
}

/** The same tree as another language shows it: its own addresses, and its own names where it has them, by the id of the page or folder. */
export function treeIn(node: SlimNode, language: Language, names: Readonly<Record<string, string>>): SlimNode {
  const { $id, name, url, children } = node;
  return {
    ...node,
    name: names[String($id)] ?? name,
    ...(typeof url === 'string' ? { url: pathIn(language, url) } : {}),
    ...(Array.isArray(children) ? { children: children.map((child) => treeIn(child, language, names)) } : {}),
  };
}
