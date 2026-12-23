import type { ComponentProps } from 'react';
import { Link as RouterLink, useLocation } from 'react-router';
import { languageOf, linkIn } from '../../src/languages';

type LinkProps = Omit<ComponentProps<typeof RouterLink>, 'to'> & { to: string };

/** The router link of the site: it stays in the language of the page and loads its target when the pointer or focus reaches it. */
export function Link({ to, ...props }: LinkProps) {
  return <RouterLink prefetch="intent" {...props} to={linkIn(languageOf(useLocation().pathname), to)} />;
}
