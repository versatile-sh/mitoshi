import type { ComponentProps } from 'react';
import { useLocation } from 'react-router';
import { RouteLink } from '@/kit/router/route-link';
import { languageOf, linkIn } from '../../src/languages';

/** The address a link has on the page on screen: in the same language when the target has it. */
export function useLinkTo(): (to: string) => string {
  const language = languageOf(useLocation().pathname);
  return (to) => linkIn(language, to);
}

/** The router link of the site: it stays in the language of the page and loads its target when the pointer or focus reaches it. */
export function Link({ to, ...props }: ComponentProps<typeof RouteLink>) {
  return <RouteLink {...props} to={useLinkTo()(to)} />;
}
