import { Link } from '@/components/site-link';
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

/** What a company asks first: four facts, each with the page that proves it, and the pages for the person who does the review. */
export function Enterprise() {
  const text = useText().enterprise;
  return (
    <section id="enterprise" className="enterprise" aria-labelledby="enterprise-title">
      <div className="words">
        <h2 id="enterprise-title">{text.title}</h2>
        <p>
          {text.text} <Link to={docRoutes.deploy}>{text.more}</Link>.
        </p>
      </div>
      <ul className="facts">
        {facts.map(([id, to]) => (
          <li key={id}>
            <h3>
              <Link to={to}>{text.facts[id].name}</Link>
            </h3>
            <p>{text.facts[id].text}</p>
          </li>
        ))}
      </ul>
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
