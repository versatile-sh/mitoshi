import { Link } from '@/components/site-link';
import { SiteHeader } from '@/components/site-header';
import { SiteFooter } from '@/components/site-footer';
import { PageShell } from '@/components/page-shell';
import { button } from '@/lib/skin';
import { docRoutes } from '../../src/nav';

/** Search metadata shared by the SPA fallback and every rendered 404. */
export function NotFoundMeta() {
  return (
    <>
      <title>Mitoshi · Page not found</title>
      <meta name="robots" content="noindex" />
    </>
  );
}

export default function NotFound({ error }: { error?: string }) {
  return (
    <PageShell>
      <SiteHeader />
      {error ? <title>Mitoshi · Error</title> : <NotFoundMeta />}
      <main id="main" className="frame page-main">
        <div className="not-found">
          <h1>{error ? 'This page could not load.' : 'This page is not here.'}</h1>
          <p>{error ?? 'Check the address, or start from the documentation.'}</p>
          <Link className={button()} to={docRoutes.home}>
            Open the docs
          </Link>
        </div>
      </main>
      <SiteFooter />
    </PageShell>
  );
}
