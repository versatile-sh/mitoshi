import '../landing.css';
import '../run.css';
import '../story.css';
import '../system.css';
import '../works-with.css';
import '../enterprise.css';
import { SiteHeader } from '@/components/site-header';
import { SiteFooter } from '@/components/site-footer';
import { PageShell } from '@/components/page-shell';
import { DrawLater } from '@/components/draw-later';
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
import { Close } from '@/components/close';
import { faqPage, seo, softwareApplication } from '@/lib/seo';
import { textOf } from '@/lib/text';
import { languageOf, pathIn } from '../../src/languages';
import type { Route } from './+types/home';

export function meta({ matches, location }: Route.MetaArgs) {
  const text = textOf(matches);
  return seo({
    path: pathIn(languageOf(location.pathname), '/'),
    text,
    title: text.meta.title,
    description: text.meta.description,
    ogTitle: text.hero.title,
    extra: [softwareApplication(text.meta.description), faqPage(text.faq.items)],
  });
}

export default function Home() {
  return (
    <PageShell className="landing">
      <SiteHeader />
      <DrawLater>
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
        <Close />
      </DrawLater>
      <SiteFooter />
    </PageShell>
  );
}
