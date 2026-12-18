import type { ComponentProps } from 'react';
import { Link as RouterLink } from 'react-router';

/** The router link of the site: it loads the target route when the pointer or focus reaches it. */
export function Link(props: ComponentProps<typeof RouterLink>) {
  return <RouterLink prefetch="intent" {...props} />;
}
