import { useState, type ComponentProps } from 'react';
import { useLocation } from 'react-router';
import { Menu, Search, X } from 'lucide-react';
import { useSearchContext } from 'fumadocs-ui/contexts/search';
import { SidebarTrigger } from 'fumadocs-ui/layouts/notebook/slots/sidebar';
import { Link } from '@/components/site-link';
import { GitHubMark, Logo } from '@/components/logo';
import { ThemeToggle } from '@/components/theme-toggle';
import { docRoutes } from '../../src/nav';
import { button } from '@/lib/skin';
import { repoUrl } from '@/lib/shared';

const links = [
  { to: docRoutes.home, label: 'Docs', prefix: '/docs', not: ['/docs/deploy', '/docs/security'] },
  { to: '/blog', label: 'Blog', prefix: '/blog', not: [] },
  { to: docRoutes.deploy, label: 'Deploy', prefix: '/docs/deploy', not: [] },
  { to: docRoutes.security, label: 'Security', prefix: '/docs/security', not: [] },
] as const;

function NavLinks({ onPick }: { onPick?: () => void }) {
  const { pathname } = useLocation();
  const on = (prefix: string, not: readonly string[]) => (pathname.startsWith(prefix) && !not.some((n) => pathname.startsWith(n))) || undefined;
  return (
    <>
      {links.map((link) => (
        <Link key={link.to} className="site-nav-link" data-active={on(link.prefix, link.not)} to={link.to} onClick={onPick}>
          {link.label}
        </Link>
      ))}
      <a className="site-nav-link" href={repoUrl}>
        Source
      </a>
    </>
  );
}

/** The one header of the site: the same element on the landing page and every docs page, so nothing moves between them. */
export function SiteHeader({ docs = false, ...props }: ComponentProps<'header'> & { docs?: boolean }) {
  const { setOpenSearch } = useSearchContext();
  const [menu, setMenu] = useState(false);
  return (
    <header {...props} className="site-header" data-docs={docs || undefined}>
      <div className="site-header-inner">
        <div className="site-brand">
          {docs ? <SidebarTrigger className="icon-button site-sidebar-trigger" aria-label="Open the docs menu" /> : null}
          <Link to="/" aria-label="Mitoshi, home">
            <Logo />
          </Link>
        </div>
        <nav className="site-nav" aria-label="Main">
          <NavLinks />
        </nav>
        <div className="site-tools">
          <Link className={`${button({ size: 'sm' })} site-cta`} to={docRoutes.home}>
            Read the docs
          </Link>
          <button type="button" className="icon-button" aria-label="Search" onClick={() => setOpenSearch(true)}>
            <Search aria-hidden="true" />
          </button>
          <a className="icon-button" href={repoUrl} aria-label="GitHub" title="GitHub">
            <GitHubMark />
          </a>
          <ThemeToggle />
          <button type="button" className="icon-button site-menu-button" aria-expanded={menu} aria-label={menu ? 'Close the menu' : 'Open the menu'} onClick={() => setMenu((v) => !v)}>
            {menu ? <X aria-hidden="true" /> : <Menu aria-hidden="true" />}
          </button>
        </div>
      </div>
      <div className="site-menu" hidden={!menu}>
        <NavLinks onPick={() => setMenu(false)} />
      </div>
    </header>
  );
}

/** The header slot of the docs layout. */
export function DocsHeader(props: ComponentProps<'header'>) {
  return <SiteHeader {...props} docs />;
}
