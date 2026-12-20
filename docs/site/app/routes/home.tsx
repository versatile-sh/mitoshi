import '../landing.css';
import '../screens.css';
import '../gallery.css';
import '../tour.css';
import { SiteHeader } from '@/components/site-header';
import { SiteFooter } from '@/components/site-footer';
import { PageShell } from '@/components/page-shell';
import { Hero } from '@/components/hero';
import { Gallery } from '@/components/gallery';
import { Tour } from '@/components/tour';
import { How } from '@/components/how';
import { Enterprise } from '@/components/enterprise';
import { Stack } from '@/components/stack';
import { Agent } from '@/components/agent';
import { Faq } from '@/components/faq';
import { Closing } from '@/components/closing';
import { faq } from '@/lib/copy';
import { faqPage, seo, softwareApplication } from '@/lib/seo';
import { meta as siteMeta } from '@/lib/shared';

export function meta() {
  return seo({
    path: '',
    title: siteMeta.title,
    description: siteMeta.description,
    ogTitle: siteMeta.ogTitle,
    ogDescription: siteMeta.ogDescription,
    extra: [softwareApplication(), faqPage(faq.items)],
  });
}

export default function Home() {
  return (
    <PageShell className="landing">
      <SiteHeader home />
      <main id="main">
        <Hero />
        <Stack />
        <Tour />
        <Gallery />
        <How />
        <Agent />
        <Enterprise />
        <Faq />
        <Closing />
      </main>
      <SiteFooter />
    </PageShell>
  );
}
