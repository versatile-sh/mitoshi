import { memo, useSyncExternalStore } from 'react';
import { Logo } from '@/components/logo';
import { Family, Phrase, SiteFooter as Footer, type Outline } from '@/kit';
import { clay } from '@/kit/clay-pieces';
import { footerLinks } from '@/lib/footer-links';
import { repoBlob } from '@/lib/shared';
import { usePage } from '@/lib/page';
import { useText } from '@/lib/text';
import { languageOf, linkIn, type Language } from '../../src/languages';

const columns = Object.keys(footerLinks) as (keyof typeof footerLinks)[];

let outline: Outline | undefined;

function fetchPhrase(arrived: () => void) {
  void import('@/lib/phrase').then((m) => {
    outline = m.PHRASE.name;
    arrived();
  });
  return () => {};
}

/** The outlines of the phrase are only drawing, so they arrive after the page and weigh nothing on its first answer. */
function LaterPhrase() {
  const drawn = useSyncExternalStore(fetchPhrase, () => outline, () => undefined);
  return drawn ? <Phrase outline={drawn} /> : null;
}

const FooterIn = memo(function FooterIn({ language }: { language: Language }) {
  const { footer, hero } = useText();
  return (
    <Footer
      say={
        <>
          <span className="k-brand">
            <Logo />
          </span>
          <p>{hero.title}</p>
          <p>
            <a href={`${repoBlob}LICENSE`}>{footer.license}</a>
          </p>
        </>
      }
      columns={columns.map((column) => {
        const names: Record<string, string> = footer[column].links;
        return { title: footer[column].name, ways: Object.entries<string>(footerLinks[column]).map(([id, to]) => ({ href: linkIn(language, to), label: names[id]! })) };
      })}
    >
      <Family lang={language.id === 'en' ? 'en' : 'pt'} pieces={{ versatile: clay.ballTiny, vxc: clay.platypusTiny, live: clay.cameraTiny }} />
      <LaterPhrase />
    </Footer>
  );
});

/** The foot of every page: who makes it, five columns of links, the other products and the phrase of the site. It is drawn again only when the language changes. */
export function SiteFooter() {
  return <FooterIn language={languageOf(usePage())} />;
}
