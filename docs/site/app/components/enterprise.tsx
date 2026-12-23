import type { ReactNode } from 'react';
import { Check, X } from '@/components/icons';
import { percent, Row } from '@/components/run-rows';
import { Link } from '@/components/site-link';
import { useText } from '@/lib/text';
import { repoBlob } from '@/lib/shared';
import { keptDays, record, repositories } from '../../src/enterprise';
import { docRoutes } from '../../src/nav';

const reading = [
  ['model', docRoutes.securityModel],
  ['data', docRoutes.dataInventory],
  ['list', docRoutes.checklist],
  ['verify', docRoutes.verify],
  ['report', `${repoBlob}SECURITY.md`],
] as const;

const says = ['github', 'rules', 'opens'] as const;
const kinds = ['runs', 'audit', 'e2e', 'samples', 'logs'] as const;

/** One company account over its time: the team it belongs to and what it opens change together, and end together. */
function Account() {
  const text = useText().enterprise.account;
  const [change, end] = ['26%', '72%'];
  return (
    <ol className="rows">
      <Row name={text.account} time={text.closed} from="0%" to={end}>
        <i style={{ left: 0, width: end }}>{text.active}</i>
      </Row>
      <Row name={text.team} time="" from="0%" to={end}>
        <i style={{ left: 0, width: change }}>{text.first}</i>
        <i style={{ left: change, right: '28%' }}>{text.then}</i>
      </Row>
      <Row name={text.opens} time={text.out} from="0%" to={end}>
        <i style={{ left: 0, width: change }}>web-shop</i>
        <i style={{ left: change, right: '28%' }}>payments, refunds</i>
      </Row>
    </ol>
  );
}

/** What GitHub says, what the rules of the company say, and what is left for one person when both must say yes. */
function Opens() {
  const text = useText().enterprise.sees;
  return (
    <table>
      <thead>
        <tr>
          <td />
          {repositories.map(({ name }) => (
            <th key={name} scope="col">
              {name}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {says.map((who) => (
          <tr key={who}>
            <th scope="row">{text[who]}</th>
            {repositories.map(({ name, github, rules }) => {
              const yes = { github, rules, opens: github && rules }[who];
              return (
                <td key={name} data-yes={yes || undefined}>
                  <span className="sr-only">{yes ? text.yes : text.no}</span>
                </td>
              );
            })}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** A few rows of the record, each one tied to the row before it. */
function Record() {
  const text = useText().enterprise.record;
  return (
    <>
      <ol className="record">
        {record.map(({ at, what }) => (
          <li key={at} data-refused={what === 'refused' || undefined}>
            <time>{at}</time> {text.rows[what]}
            {what === 'refused' && (
              <strong>
                {' '}
                <X /> {text.refused}
              </strong>
            )}
          </li>
        ))}
      </ol>
      <p className="record-checked">
        <Check /> {text.checked(record.length)}
      </p>
    </>
  );
}

/** How long each kind of data stays, on one scale. */
function Kept() {
  const text = useText().enterprise.kept;
  return (
    <ol className="rows">
      {kinds.map((kind) => {
        const to = percent(keptDays[kind], keptDays.runs);
        return (
          <Row key={kind} name={text.kinds[kind]} time={text.days(keptDays[kind])} from="0%" to={to}>
            <i style={{ left: 0, width: to }} />
          </Row>
        );
      })}
    </ol>
  );
}

function Fact({ id, to, children }: { id: 'account' | 'sees' | 'record' | 'kept'; to: string; children: ReactNode }) {
  const { name, text, more, what } = useText().enterprise[id];
  return (
    <div className="fact" data-fact={id}>
      <div>
        <h3>{name}</h3>
        <p>
          {text} <Link to={to}>{more}</Link>.
        </p>
      </div>
      <figure className="exhibit">
        <figcaption>{what}</figcaption>
        {children}
      </figure>
    </div>
  );
}

/** What a company asks before it runs Mitoshi: each answer beside a drawing of it, then the pages for its reviewer. */
export function Enterprise() {
  const { title, text, more, review } = useText().enterprise;
  return (
    <section id="enterprise" className="enterprise" aria-labelledby="enterprise-title">
      <div className="words">
        <h2 id="enterprise-title">{title}</h2>
        <p>
          {text} <Link to={docRoutes.deploy}>{more}</Link>.
        </p>
      </div>
      <Fact id="account" to={docRoutes.directory}>
        <Account />
      </Fact>
      <Fact id="sees" to={docRoutes.authModel}>
        <Opens />
      </Fact>
      <Fact id="record" to={docRoutes.governance}>
        <Record />
      </Fact>
      <Fact id="kept" to={docRoutes.retention}>
        <Kept />
      </Fact>
      <div className="fact">
        <h3>{review.name}</h3>
        <ul className="reading">
          {reading.map(([id, to]) => (
            <li key={id}>
              {to.startsWith('/') ? <Link to={to}>{review.pages[id].name}</Link> : <a href={to}>{review.pages[id].name}</a>} <span>{review.pages[id].text}</span>
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}
