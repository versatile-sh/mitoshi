import { languages, pathIn } from './languages';
import { groups, routeOf } from './nav';

/** The folder addresses of the sidebar and the first page each one opens, so a group address never ends in a 404. */
export const groupRedirects: Record<string, string> = Object.fromEntries(groups.map((group) => [`/docs/${group.id}`, routeOf(group, group.entries[0]!)]));

/** The address of every page of the docs, in every language. */
export const docsUrls = (): string[] => languages.flatMap((language) => ['/docs', ...groups.flatMap((group) => group.entries.map((entry) => routeOf(group, entry)))].map((path) => pathIn(language, path)));
