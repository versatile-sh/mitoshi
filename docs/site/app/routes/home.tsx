import '../landing.css';
import '../run.css';
import '../story.css';
import '../system.css';
import '../works-with.css';
import '../enterprise.css';
import { SiteHeader } from '@/components/site-header';
import { SiteFooter } from '@/components/site-footer';
import { PageShell } from '@/components/page-shell';
import { Hero } from '@/components/hero';
import { WorksWith } from '@/components/works-with';
import { System } from '@/components/system';
import { Premise } from '@/components/premise';
import { SlowStep } from '@/components/slow-step';
import { FirstChange } from '@/components/first-change';
import { Broke } from '@/components/broke';
import { Tests } from '@/components/tests';
import { Enterprise } from '@/components/enterprise';
import { Faq } from '@/components/faq';
import { faqPage, seo, softwareApplication } from '@/lib/seo';
import { meta as siteMeta } from '@/lib/shared';
import { en } from '@/messages/en';

export function meta() {
  return seo({
    path: '',
    title: siteMeta.title,
    description: siteMeta.description,
    ogTitle: siteMeta.ogTitle,
    ogDescription: siteMeta.ogDescription,
    extra: [softwareApplication(), faqPage(en.faq.items)],
  });
}

export default function Home() {
  return (
    <PageShell className="landing">
      <SiteHeader />
      <main id="main">
        <Hero />
        <WorksWith />
        <System />
        <Premise />
        <SlowStep />
        <FirstChange />
        <Broke />
        <Tests />
        <Enterprise />
        <Faq />
      </main>
      <SiteFooter />
    </PageShell>
  );
}
