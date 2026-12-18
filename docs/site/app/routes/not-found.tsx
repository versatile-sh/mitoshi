import { HomeLayout } from 'fumadocs-ui/layouts/home';
import { Link } from '@/components/site-link';
import { baseOptions } from '@/lib/layout.shared';
import { SiteHeader } from '@/components/site-header';
import { SiteFooter } from '@/components/site-footer';
import { PageShell } from '@/components/page-shell';
import { button } from '@/lib/skin';
import { docRoutes } from '../../src/nav';

/** Search metadata shared by the SPA fallback and every rendered 404. */
export function NotFoundMeta() {
  return (
    <>
      <title>Page not found · Mitoshi</title>
      <meta name="robots" content="noindex" />
    </>
  );
}

export default function NotFound() {
  return (
    <HomeLayout {...baseOptions()} slots={{ header: SiteHeader, container: PageShell }}>
      <NotFoundMeta />
      <main id="main" className="frame page-main">
        <div className="not-found">
          <h1>This page is not here.</h1>
          <p>Check the address, or start from the documentation.</p>
          <Link className={button()} to={docRoutes.home}>
            Open the docs
          </Link>
        </div>
      </main>
      <SiteFooter />
    </HomeLayout>
  );
}
