import { ArrowRight } from 'lucide-react';
import { Link } from '@/components/site-link';
import { ProductShot } from '@/components/product-shot';
import { SectionHead } from '@/components/ui';
import { shotCopy } from '@/lib/shots';
import { button } from '@/lib/skin';
import { enterprise } from '@/lib/copy';
import { docRoutes } from '../../src/nav';

/** The controls a security reviewer checks, in six plain groups, each linked to the document that specifies it, and what is not claimed. */
export function Enterprise() {
  return (
    <section id="enterprise" className="section section-wash" aria-labelledby="enterprise-title">
      <div className="frame">
        <SectionHead id="enterprise-title" title={enterprise.title} lead={enterprise.lead}>
          <div className="enterprise-actions">
            <Link className={button({ variant: 'primary' })} to={docRoutes.enterprise}>
              Read the enterprise guide
              <ArrowRight aria-hidden="true" />
            </Link>
            <Link className={button({ variant: 'quiet' })} to={docRoutes.deploy}>
              Deploy
            </Link>
          </div>
        </SectionHead>
        <div className="shot-split">
          <ProductShot id="compliance" caption={false} sizes="(min-width: 56rem) 720px, 100vw" />
          <div className="shot-split-copy">
            <p>{shotCopy.compliance.caption}</p>
            <Link className={button({ variant: 'secondary', size: 'sm' })} to={docRoutes.governance}>
              Audit, policy and compliance
              <ArrowRight aria-hidden="true" />
            </Link>
          </div>
        </div>
        <div className="enterprise-groups">
          {enterprise.groups.map((group) => (
            <section key={group.title} className="enterprise-group" aria-labelledby={`enterprise-${group.to}`}>
              <h3 id={`enterprise-${group.to}`}>{group.title}</h3>
              <ul>
                {group.items.map((item) => (
                  <li key={item}>{item}</li>
                ))}
              </ul>
              <Link className="enterprise-link" to={docRoutes[group.to]}>
                {group.link}
                <ArrowRight aria-hidden="true" />
              </Link>
            </section>
          ))}
        </div>
        <p className="enterprise-honest">{enterprise.honest}</p>
      </div>
    </section>
  );
}
