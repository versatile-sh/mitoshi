import type { ComponentProps, ReactNode } from 'react';
import { useSearchContext } from 'fumadocs-ui/contexts/search';
import { Logo } from '@/components/logo';
import { preloadSearch } from '@/components/search-lazy';
import { useLinkTo } from '@/components/site-link';
import { KitLink, RoundButton, SiteHeader as Header } from '@/kit';
import { usePage } from '@/lib/page';
import { repoUrl } from '@/lib/shared';
import { useText } from '@/lib/text';
import { languageOf, languages, pathIn, plainPath } from '../../src/languages';
import { docRoutes } from '../../src/nav';

const places = [
  { name: 'product', to: '/#system' },
  { name: 'enterprise', to: '/#enterprise' },
  { name: 'docs', to: docRoutes.home },
  { name: 'security', to: docRoutes.security },
  { name: 'blog', to: '/blog' },
] as const;

type Place = (typeof places)[number]['name'];

/** The link of the header that a page belongs to. */
export function placeOf(address: string): Place | undefined {
  const path = plainPath(address);
  if (path.startsWith('/docs/security')) return 'security';
  if (path.startsWith('/docs')) return 'docs';
  return path.startsWith('/blog') ? 'blog' : undefined;
}

function SearchButton({ label }: { label: string }) {
  const { setOpenSearch } = useSearchContext();
  return <RoundButton icon="magnifying-glass" label={label} onPointerEnter={preloadSearch} onFocus={preloadSearch} onClick={() => setOpenSearch(true)} />;
}

/** The one header of the site: the brand, five links, search, the language, the theme, the source and the way to start. */
export function SiteHeader({ leading, ...props }: ComponentProps<'header'> & { leading?: ReactNode }) {
  const { header: text, page: said } = useText();
  const page = usePage();
  const linkTo = useLinkTo();
  const here = placeOf(page);
  const landing = plainPath(page) === '/';
  return (
    <Header
      {...props}
      leading={leading}
      brand={
        <KitLink className="k-brand" href={linkTo('/')} aria-label={text.home}>
          <Logo />
        </KitLink>
      }
      ways={places.map(({ name, to }) => ({ href: linkTo(to), label: text[name], current: name === here }))}
      words={{ menu: text.menu, close: text.closeMenu, theme: text.theme, language: said.language, code: 'GitHub' }}
      tools={<SearchButton label={text.search} />}
      tongues={languages.map((language) => ({ href: pathIn(language, page), tag: language.tag, name: language.name, short: language.tag.slice(0, 2).toUpperCase(), current: language === languageOf(page) }))}
      code={repoUrl}
      action={landing ? undefined : { href: linkTo(docRoutes.quickStart), label: text.quickStart }}
    />
  );
}
