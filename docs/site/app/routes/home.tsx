import '../landing.css';
import '../live-run.css';
import { SiteHeader } from '@/components/site-header';
import { SiteFooter } from '@/components/site-footer';
import { PageShell } from '@/components/page-shell';
import { Hero } from '@/components/hero';
import { Faq } from '@/components/faq';
import { Start } from '@/components/start';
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
      <SiteHeader />
      <main id="main">
        <Hero />
        <Faq />
        <Start />
      </main>
      <SiteFooter />
    </PageShell>
  );
}
