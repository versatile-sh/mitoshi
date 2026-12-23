import { useLocation } from 'react-router';
import { LanguageLinks } from '@/components/language-links';
import { Logo } from '@/components/logo';
import { Link } from '@/components/site-link';
import { org, repoBlob, repoUrl } from '@/lib/shared';
import { useText } from '@/lib/text';
import { inEveryLanguage, languageOf } from '../../src/languages';
import { docRoutes } from '../../src/nav';
import type { Messages } from '@/messages/en';

type Columns = Omit<Messages['footer'], 'license'>;

const targets: { [Column in keyof Columns]: Record<keyof Columns[Column]['links'], string> } = {
  product: {
    portal: docRoutes.portal,
    failures: docRoutes.diagnosis,
    tests: docRoutes.tests,
    tuning: docRoutes.tuning,
    cost: docRoutes.cost,
    alerts: docRoutes.alerting,
    integrations: docRoutes.integrations,
  },
  docs: { what: docRoutes.what, start: docRoutes.quickStart, faq: docRoutes.faq, config: docRoutes.config, api: docRoutes.api, agents: docRoutes.agents, blog: '/blog' },
  deploy: { methods: docRoutes.deploy, team: docRoutes.teamServer, upgrade: docRoutes.upgrade, backup: docRoutes.backup, releases: docRoutes.releases },
  security: { enterprise: docRoutes.enterprise, model: docRoutes.securityModel, signIn: docRoutes.identity, verify: docRoutes.verify, report: `${repoBlob}SECURITY.md` },
  versatile: { site: org.url, source: repoUrl, vxc: 'https://vxc.versatile.sh', all: org.github },
};

const columns = Object.keys(targets) as (keyof Columns)[];

function Languages() {
  const { pathname } = useLocation();
  if (!inEveryLanguage(pathname)) return null;
  return (
    <p className="footer-languages">
      <span>{languageOf(pathname).name}</span> <LanguageLinks />
    </p>
  );
}

/** The foot of every page: the brand, five columns of links, the licence and the languages. */
export function SiteFooter() {
  const { footer, hero } = useText();
  return (
    <footer className="site-footer">
      <div className="footer-grid">
        <div className="footer-brand">
          <Logo />
          <p>{hero.title}</p>
        </div>
        {columns.map((column) => {
          const names: Record<string, string> = footer[column].links;
          return (
            <nav key={column} className="footer-col" aria-label={footer[column].name}>
              <h2>{footer[column].name}</h2>
              {Object.entries<string>(targets[column]).map(([id, to]) =>
                to.startsWith('/') ? (
                  <Link key={id} to={to}>
                    {names[id]}
                  </Link>
                ) : (
                  <a key={id} href={to}>
                    {names[id]}
                  </a>
                ),
              )}
            </nav>
          );
        })}
      </div>
      <div className="footer-end">
        <p>
          <a href={`${repoBlob}LICENSE`}>{footer.license}</a>
        </p>
        <Languages />
      </div>
    </footer>
  );
}
