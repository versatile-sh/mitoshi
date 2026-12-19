import type { ComponentProps } from 'react';
import { Link } from '@/components/site-link';

/** The link fumadocs renders for sidebar, table-of-contents and MDX links: the site link for a path, a plain anchor for an href-less or in-page one, whose address a router would resolve differently on the server and the client. */
export function PrefetchLink({ href, prefetch: _prefetch, ...props }: ComponentProps<'a'> & { prefetch?: boolean }) {
  return href === undefined || href.startsWith('#') ? <a {...props} href={href} /> : <Link {...props} to={href} />;
}
