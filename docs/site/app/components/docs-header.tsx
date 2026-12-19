import type { ComponentProps } from 'react';
import { SidebarTrigger } from 'fumadocs-ui/layouts/notebook/slots/sidebar';
import { SidebarSimple } from '@/components/icons';
import { SiteHeader } from '@/components/site-header';

/** The header slot of the docs layout: the site header with the sidebar trigger, kept apart so the landing page does not load the docs sidebar. */
export function DocsHeader(props: ComponentProps<'header'>) {
  return <SiteHeader {...props} docs leading={
        <SidebarTrigger className="icon-button site-sidebar-trigger" aria-label="Open the docs menu">
          <SidebarSimple aria-hidden="true" />
        </SidebarTrigger>
      } />;
}
