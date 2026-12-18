import type { ComponentProps } from 'react';
import { Link } from '@/components/site-link';

/** The link fumadocs renders for sidebar, table-of-contents and MDX links: the site link for a path, a plain anchor for an href-less one. */
export function PrefetchLink({ href, prefetch: _prefetch, ...props }: ComponentProps<'a'> & { prefetch?: boolean }) {
  return href === undefined ? <a {...props} /> : <Link {...props} to={href} />;
}
