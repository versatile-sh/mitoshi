import { Link } from '@/components/site-link';
import { SiteHeader } from '@/components/site-header';
import { SiteFooter } from '@/components/site-footer';
import { PageShell } from '@/components/page-shell';
import { button } from '@/lib/skin';
import { useText } from '@/lib/text';
import { docRoutes } from '../../src/nav';

/** What stands where a page is missing, or where it could not load; `broken` may name the reason. */
export default function NotFound({ broken = false }: { broken?: boolean | string }) {
  const text = useText().page;
  return (
    <PageShell>
      <SiteHeader />
      <title>{`Mitoshi · ${broken ? text.broken : text.missing}`}</title>
      {!broken && <meta name="robots" content="noindex" />}
      <main id="main" className="page-main">
        <div className="not-found">
          <h1>{broken ? text.brokenTitle : text.missingTitle}</h1>
          <p>{typeof broken === 'string' ? broken : broken ? text.brokenText : text.missingText}</p>
          <Link className={button()} to={docRoutes.home}>
            {text.openDocs}
          </Link>
        </div>
      </main>
      <SiteFooter />
    </PageShell>
  );
}
