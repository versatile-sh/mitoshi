import { LinkRows } from '@/components/link-rows';
import { Link } from '@/components/site-link';
import { Clay } from '@/kit';
import { clay } from '@/kit/clay-pieces';
import { repoBlob } from '@/lib/shared';
import { useText } from '@/lib/text';
import { docRoutes } from '../../src/nav';

const facts = [
  ['account', docRoutes.directory],
  ['sees', docRoutes.authModel],
  ['record', docRoutes.governance],
  ['kept', docRoutes.retention],
] as const;

const reading = [
  ['model', docRoutes.securityModel],
  ['data', docRoutes.dataInventory],
  ['list', docRoutes.checklist],
  ['verify', docRoutes.verify],
  ['report', `${repoBlob}SECURITY.md`],
] as const;

/** What a company asks first: four facts, each a row that leads to the page that proves it, and the pages for the person who does the review. */
export function Enterprise() {
  const text = useText().enterprise;
  return (
    <section id="enterprise" className="k-wide k-part security" aria-labelledby="enterprise-title">
      <div className="security-head">
        <Clay piece={clay.stampViolet} size="var(--clay-head)" />
        <div className="k-part-head">
          <h2 id="enterprise-title">{text.title}</h2>
          <p className="k-lead">
            {text.text} <Link to={docRoutes.deploy}>{text.more}</Link>.
          </p>
        </div>
      </div>
      <LinkRows rows={facts.map(([id, to]) => ({ id, to, name: text.facts[id].name, say: text.facts[id].text }))} />
      <div className="reading">
        <h3>{text.review}</h3>
        <ul>
          {reading.map(([id, to]) => (
            <li key={id}>
              <Link to={to}>{text.pages[id]}</Link>
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}
