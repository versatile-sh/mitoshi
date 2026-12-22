import '../landing.css';
import '../live-run.css';
import '../story.css';
import { SiteHeader } from '@/components/site-header';
import { SiteFooter } from '@/components/site-footer';
import { PageShell } from '@/components/page-shell';
import { Hero } from '@/components/hero';
import { OneStep } from '@/components/one-step';
import { FirstChange } from '@/components/first-change';
import { Cause } from '@/components/cause';
import { LogLines } from '@/components/log-lines';
import { Tests } from '@/components/tests';
import { Agent } from '@/components/agent';
import { Scale } from '@/components/scale';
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
        <OneStep />
        <FirstChange />
        <Cause />
        <LogLines />
        <Tests />
        <Agent />
        <Scale />
        <Faq />
        <Start />
      </main>
      <SiteFooter />
    </PageShell>
  );
}
