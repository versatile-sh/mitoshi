import type { ComponentProps } from 'react';
import { SidebarTrigger } from 'fumadocs-ui/layouts/notebook/slots/sidebar';
import { SidebarSimple } from '@/components/icons';
import { SiteHeader } from '@/components/site-header';
import { useText } from '@/lib/text';

/** The header slot of the docs layout: the site header with the sidebar trigger, kept apart so the landing page does not load the docs sidebar. */
export function DocsHeader(props: ComponentProps<'header'>) {
  const { menu } = useText().docs;
  return (
    <SiteHeader
      {...props}
      docs
      leading={
        <SidebarTrigger className="icon-button site-sidebar-trigger" aria-label={menu}>
          <SidebarSimple aria-hidden="true" />
        </SidebarTrigger>
      }
    />
  );
}
