import type { ComponentProps } from 'react';

/** The container of a page outside the docs: a plain element, so the page's own main is the only main landmark. */
export function PageShell({ ref: _ref, className, ...props }: ComponentProps<'main'>) {
  return <div id="nd-home-layout" {...props} className={className ? `flex flex-1 flex-col ${className}` : 'flex flex-1 flex-col'} />;
}
