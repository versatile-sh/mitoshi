import { useState } from 'react';
import { ArrowRight } from '@/components/icons';
import { Hourglass, ListMagnifyingGlass, Package, SignIn, type Icon } from '@/components/marks';
import { Link } from '@/components/site-link';
import { Screen, SectionHead, Segmented } from '@/components/ui';
import { button } from '@/lib/skin';
import { trust } from '@/lib/copy';
import { identities } from '@/lib/sample';
import { docRoutes } from '../../src/nav';

type Id = (typeof identities)[number]['id'];

const marks: Record<(typeof trust.items)[number]['title'], Icon> = { 'Sign-in': SignIn, Retention: Hourglass, Audit: ListMagnifyingGlass, 'Supply chain': Package };

/** Two sample people open the same private run: one is allowed by GitHub and by the policy, the other is told no, and the four controls behind that answer. */
export function Trust() {
  const [id, setId] = useState<Id>('maya');
  const who = identities.find((i) => i.id === id) ?? identities[0];
  return (
    <section id="trust" className="section" aria-labelledby="trust-title">
      <div className="frame">
        <SectionHead id="trust-title" title={trust.title} lead={trust.lead} />
        <div className="trust">
          <div className="trust-demo">
            <Segmented label="Sample person" value={id} options={identities.map((i) => ({ value: i.id, label: i.name }))} onChange={setId} />
            <Screen title="Run #184 · acme/checkout">
              <div className="gate" data-allowed={who.allowed || undefined}>
                <p className="gate-who">{who.name} opens run #184 of a private repository.</p>
                <ol className="gate-checks">
                  <li data-pass={who.allowed || undefined}>
                    <span className="gate-mark">
                      {who.allowed ? 'Yes' : 'No'}
                    </span>
                    <span>{who.note}</span>
                  </li>
                  <li data-pass={who.allowed || undefined}>
                    <span className="gate-mark">
                      {who.allowed ? 'Yes' : 'No'}
                    </span>
                    <span>{who.allowed ? 'The organization policy allows reading runs.' : 'Both checks must pass. The default answer is no.'}</span>
                  </li>
                </ol>
                <p className="gate-result" aria-live="polite">
                  <strong>{who.allowed ? 'Allowed.' : 'Denied.'}</strong> {who.allowed ? 'The run and its logs open.' : 'The run does not open.'}
                </p>
              </div>
            </Screen>
            <p className="trust-rule">{trust.rule}</p>
          </div>
          <div className="trust-list">
            <ul>
              {trust.items.map((item) => {
                const Mark = marks[item.title];
                return (
                  <li key={item.title}>
                    <h3 className="card-title">
                      <Mark className="card-icon" />
                      {item.title}
                    </h3>
                    <p>{item.text}</p>
                  </li>
                );
              })}
            </ul>
            <p className="trust-flow">{trust.flow}</p>
            <div className="trust-actions">
              <Link className={button({ variant: 'secondary' })} to={docRoutes.security}>
                Review security
                <ArrowRight aria-hidden="true" />
              </Link>
              <Link className={button({ variant: 'quiet' })} to={docRoutes.verify}>
                Verify a release
              </Link>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
