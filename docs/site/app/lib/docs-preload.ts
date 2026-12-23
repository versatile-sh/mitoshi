import { documentOf, sourceIn } from '@/lib/source';
import { docsRoute } from '@/lib/shared';
import { whenIdle } from '@/lib/idle';
import { languageOf, plainPath, type Language } from '../../src/languages';

function linked(href: string) {
  const { pathname } = new URL(href, window.location.href);
  const path = plainPath(pathname);
  if (path !== docsRoute && !path.startsWith(`${docsRoute}/`)) return undefined;
  const language = languageOf(pathname);
  const page = sourceIn(language).getPage(path.slice(docsRoute.length).split('/').filter((slug) => slug.length > 0));
  return page && documentOf(language, page.path);
}

/** Loads the code of the docs page a link points to, so following it needs no network. */
export function preloadDocsPage(href: string): void {
  void linked(href)?.preload().catch(() => {});
}

/** Loads the code of every docs page of a language, one after another, while the browser is idle. */
export function preloadAllDocsPages(language: Language): () => void {
  const pages = sourceIn(language).getPages();
  let index = 0;
  let stopped = false;
  let cancel = () => {};
  const step = () => {
    const page = pages[index++];
    if (!page || stopped) return;
    void (documentOf(language, page.path)?.preload() ?? Promise.resolve())
      .catch(() => {})
      .then(() => {
        if (!stopped) cancel = whenIdle(step);
      });
  };
  cancel = whenIdle(step);
  return () => {
    stopped = true;
    cancel();
  };
}
