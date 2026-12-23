import { languages, pathIn } from './languages';
import { groups, routeOf } from './nav';

/** The address of every page of the docs, in every language. */
export const docsUrls = (): string[] => languages.flatMap((language) => ['/docs', ...groups.flatMap((group) => group.entries.map((entry) => routeOf(group, entry)))].map((path) => pathIn(language, path)));
