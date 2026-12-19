import { HomeLayout } from 'fumadocs-ui/layouts/home';
import { baseOptions } from '@/lib/layout.shared';
import { SiteHeader } from '@/components/site-header';
import { SiteFooter } from '@/components/site-footer';
import { PageShell } from '@/components/page-shell';
import { Hero } from '@/components/hero';
import { Problem } from '@/components/problem';
import { Tour } from '@/components/tour';
import { Gallery } from '@/components/gallery';
import { How } from '@/components/how';
import { Hotplug } from '@/components/hotplug';
import { Setup } from '@/components/setup';
import { Trust } from '@/components/trust';
import { Enterprise } from '@/components/enterprise';
import { Stack } from '@/components/stack';
import { Agent } from '@/components/agent';
import { Compare } from '@/components/compare';
import { Faq } from '@/components/faq';
import { Closing } from '@/components/closing';
import { faq } from '@/lib/copy';
import { faqPage, seo, softwareApplication } from '@/lib/seo';
import { meta as siteMeta } from '@/lib/shared';

export function meta() {
  return seo({ path: '', title: siteMeta.title, description: siteMeta.description, ogTitle: siteMeta.ogTitle, ogDescription: siteMeta.ogDescription, extra: [softwareApplication(), faqPage(faq.items)] });
}

export default function Home() {
  return (
    <HomeLayout {...baseOptions()} slots={{ header: SiteHeader, container: PageShell }}>
      <main id="main">
        <Hero />
        <Problem />
        <Tour />
        <Gallery />
        <How />
        <Hotplug />
        <Setup />
        <Trust />
        <Enterprise />
        <Stack />
        <Agent />
        <Compare />
        <Faq />
        <Closing />
      </main>
      <SiteFooter />
    </HomeLayout>
  );
}
