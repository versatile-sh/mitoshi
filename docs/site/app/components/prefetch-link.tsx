import type { ComponentProps } from 'react';
import { Link } from '@/components/site-link';

const preload = (href: string) => () => void import('@/lib/docs-preload').then((m) => m.preloadDocsPage(href));

/** The link fumadocs renders for sidebar, table-of-contents and MDX links: the site link for a path, which loads the target docs page on intent, and a plain anchor for an href-less or in-page one, whose address a router would resolve differently on the server and the client. */
export function PrefetchLink({ href, prefetch: _prefetch, ...props }: ComponentProps<'a'> & { prefetch?: boolean }) {
  if (href === undefined || href.startsWith('#')) return <a {...props} href={href} />;
  const intent = preload(href);
  return (
    <Link
      {...props}
      to={href}
      onPointerEnter={(e) => (intent(), props.onPointerEnter?.(e))}
      onFocus={(e) => (intent(), props.onFocus?.(e))}
      onTouchStart={(e) => (intent(), props.onTouchStart?.(e))}
    />
  );
}
