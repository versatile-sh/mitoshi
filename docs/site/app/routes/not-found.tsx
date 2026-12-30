import { useLocation } from 'react-router';
import { SiteHeader } from '@/components/site-header';
import { useLinkTo } from '@/components/site-link';
import { Button, Clay, PageHead } from '@/kit';
import { clay } from '@/kit/clay-pieces';
import { PageContext } from '@/lib/page';
import { useText } from '@/lib/text';
import { languageOf, pathIn } from '../../src/languages';
import { docRoutes } from '../../src/nav';

/** What stands where a page is missing, or where it could not load; `broken` may name the reason. */
export default function NotFound({ broken = false }: { broken?: boolean | string }) {
  const text = useText().page;
  const linkTo = useLinkTo();
  const home = pathIn(languageOf(useLocation().pathname), '/');
  return (
    <PageContext value={home}>
      <div className="site">
        <SiteHeader />
        <title>{`Mitoshi · ${broken ? text.broken : text.missing}`}</title>
        {!broken && <meta name="robots" content="noindex" />}
        <main id="main" className="k-wide lost">
          <Clay piece={clay.unpluggedViolet} size="clamp(10rem, 22vw, 15rem)" first arrives />
          <PageHead name={broken ? text.brokenTitle : text.missingTitle} say={typeof broken === 'string' ? broken : broken ? text.brokenText : text.missingText}>
            <Button main size="large" href={linkTo(docRoutes.home)}>
              {text.openDocs}
            </Button>
          </PageHead>
        </main>
      </div>
    </PageContext>
  );
}
