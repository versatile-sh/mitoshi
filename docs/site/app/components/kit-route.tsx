import type { LinkProps } from '@/kit';
import { RouteLink as Link } from '@/kit/router/route-link';

/** Loads the code of the docs page an address leads to, once the reader shows the intent to open it. */
export const preloadOn = (href: string) => () => void import('@/lib/docs-preload').then((m) => m.preloadDocsPage(href));

/** The link of the kit's parts. Its address already names its language; the page it leads to loads on intent. */
export function RouteLink({ href, hrefLang, ...props }: LinkProps) {
  const intent = preloadOn(href);
  return <Link {...props} to={href} hrefLang={hrefLang} preventScrollReset={hrefLang !== undefined} onPointerEnter={intent} onFocus={intent} onTouchStart={intent} />;
}
