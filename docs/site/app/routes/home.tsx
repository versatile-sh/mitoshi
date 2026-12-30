import '../landing.css';
import '../run.css';
import { PageShell } from '@/components/page-shell';
import { DrawLater } from '@/components/draw-later';
import { Hero } from '@/components/hero';
import { System } from '@/components/system';
import { WorksWith } from '@/components/works-with';
import { FirstChange } from '@/components/first-change';
import { Broke } from '@/components/broke';
import { Enterprise } from '@/components/enterprise';
import { Faq } from '@/components/faq';
import { Close } from '@/components/close';
import { faqPage, seo, softwareApplication } from '@/lib/seo';
import { textOf } from '@/lib/text';
import { languageOf, pathIn } from '../../src/languages';
import type { Route } from './+types/home';

export function meta({ matches, location }: Route.MetaArgs) {
  const text = textOf(matches);
  const language = languageOf(location.pathname);
  return seo({
    path: pathIn(language, '/'),
    text,
    title: text.meta.title,
    description: text.meta.description,
    extra: [softwareApplication(language), faqPage(text.faq.items)],
  });
}

export default function Home() {
  return (
    <PageShell>
      <DrawLater>
        <Hero />
        <System />
        <FirstChange />
        <Broke />
        <WorksWith />
        <Enterprise />
        <Faq />
        <Close />
      </DrawLater>
    </PageShell>
  );
}
