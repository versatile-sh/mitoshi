import { useState, type ComponentProps, type ReactNode } from 'react';
import { useSearchContext } from 'fumadocs-ui/contexts/search';
import { List, MagnifyingGlass, X } from '@/components/icons';
import { LanguageLinks } from '@/components/language-links';
import { GitHubMark, Logo } from '@/components/logo';
import { preloadSearch } from '@/components/search-lazy';
import { Link } from '@/components/site-link';
import { ThemeToggle } from '@/components/theme-toggle';
import { usePage } from '@/lib/page';
import { repoUrl } from '@/lib/shared';
import { button } from '@/lib/skin';
import { useText } from '@/lib/text';
import { plainPath } from '../../src/languages';
import { docRoutes } from '../../src/nav';

const links = [
  { name: 'product', to: '/#system' },
  { name: 'enterprise', to: '/#enterprise' },
  { name: 'docs', to: docRoutes.home },
  { name: 'security', to: docRoutes.security },
  { name: 'blog', to: '/blog' },
] as const;

type Place = (typeof links)[number]['name'];

/** The link of the header that a page belongs to. */
export function placeOf(address: string): Place | undefined {
  const path = plainPath(address);
  if (path.startsWith('/docs/security')) return 'security';
  if (path.startsWith('/docs')) return 'docs';
  return path.startsWith('/blog') ? 'blog' : undefined;
}

function NavLinks({ onPick }: { onPick?: () => void }) {
  const text = useText().header;
  const here = placeOf(usePage());
  return links.map(({ name, to }) => (
    <Link key={name} className="site-nav-link" data-active={name === here || undefined} to={to} onClick={onPick}>
      {text[name]}
    </Link>
  ));
}

/** The one header of the site: the brand, five links, search, the source, the language, the theme and the way to start. */
export function SiteHeader({ docs = false, leading, ...props }: ComponentProps<'header'> & { docs?: boolean; leading?: ReactNode }) {
  const text = useText().header;
  const { setOpenSearch } = useSearchContext();
  const [menu, setMenu] = useState(false);
  const search = { onPointerEnter: preloadSearch, onFocus: preloadSearch, onClick: () => setOpenSearch(true) };
  return (
    <header {...props} className="site-header" data-docs={docs || undefined}>
      <div className="site-header-inner">
        <div className="site-brand">
          {leading}
          <Link to="/" aria-label={text.home}>
            <Logo />
          </Link>
        </div>
        <nav className="site-nav" aria-label={text.main}>
          <NavLinks />
        </nav>
        <div className="site-tools">
          {docs && (
            <button type="button" className="search-field" {...search}>
              <MagnifyingGlass /> {text.searchDocs}
            </button>
          )}
          <button type="button" className="icon-button" aria-label={text.search} title={text.search} {...search}>
            <MagnifyingGlass />
          </button>
          <a className="icon-button site-source" href={repoUrl} aria-label="GitHub" title="GitHub">
            <GitHubMark />
          </a>
          <LanguageLinks className="site-nav-link site-language" />
          <ThemeToggle />
          <Link className={`${button({ variant: 'secondary', size: 'sm' })} site-start`} to={docRoutes.quickStart}>
            {text.quickStart}
          </Link>
          <button type="button" className="icon-button site-menu-button" aria-expanded={menu} aria-label={menu ? text.closeMenu : text.openMenu} onClick={() => setMenu((open) => !open)}>
            {menu ? <X /> : <List />}
          </button>
        </div>
      </div>
      <nav className="site-menu" aria-label={text.menu} hidden={!menu}>
        <NavLinks onPick={() => setMenu(false)} />
        <a className="site-nav-link site-menu-source" href={repoUrl}>
          GitHub
        </a>
      </nav>
    </header>
  );
}
