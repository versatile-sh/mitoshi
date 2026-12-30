import type { ComponentProps } from 'react';
import { SiteHeader } from '@/components/site-header';
import { DocsMenu } from '@/kit/docs/docs-menu';
import { useText } from '@/lib/text';

/** The header slot of the docs layout: the site header with the button of the docs menu, kept apart so the landing page does not load the docs sidebar. */
export function DocsHeader(props: ComponentProps<'header'>) {
  return <SiteHeader {...props} leading={<DocsMenu label={useText().docs.menu} />} />;
}
