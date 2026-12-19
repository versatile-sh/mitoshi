import { docs, source } from '@/lib/source';
import { docsRoute } from '@/lib/shared';

function pageOf(href: string) {
  const { pathname } = new URL(href, window.location.href);
  if (pathname !== docsRoute && !pathname.startsWith(`${docsRoute}/`)) return undefined;
  const slugs = pathname.slice(docsRoute.length).split('/').filter((s) => s.length > 0);
  return source.getPage(slugs);
}

/** Loads the code of the docs page a link points to, so following it needs no network. */
export function preloadDocsPage(href: string): void {
  const page = pageOf(href);
  if (page) void docs.getPage(page.path)?.preload().catch(() => {});
}

/** Loads the code of every docs page, one after another, while the browser is idle. */
export function preloadAllDocsPages(): () => void {
  const pages = source.getPages();
  const idle = window.requestIdleCallback ?? ((run: () => void) => window.setTimeout(run, 200));
  const cancel = window.cancelIdleCallback ?? window.clearTimeout;
  let index = 0;
  let stopped = false;
  let id = 0;
  const step = () => {
    const page = pages[index++];
    if (!page || stopped) return;
    void (docs.getPage(page.path)?.preload() ?? Promise.resolve())
      .catch(() => {})
      .then(() => {
        if (!stopped) id = idle(step);
      });
  };
  id = idle(step);
  return () => {
    stopped = true;
    cancel(id);
  };
}
