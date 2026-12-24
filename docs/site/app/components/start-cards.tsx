import { CaretDown } from '@/components/icons';
import { Link } from '@/components/site-link';
import { Inline } from '@/components/ui';
import { useText } from '@/lib/text';
import { docRoutes } from '../../src/nav';

const starts = [
  ['local', docRoutes.quickStart],
  ['command', docRoutes.localRuns],
  ['example', '/#insights'],
  ['machine', docRoutes.sampler],
  ['team', docRoutes.deploy],
  ['agent', docRoutes.agents],
] as const;

/** The six starting points of the docs home: each is a direct path to a result you can check. */
export function StartCards() {
  const text = useText().docs.starts;
  return (
    <ul className="start-rows not-prose">
      {starts.map(([id, to]) => (
        <li key={id}>
          <Link to={to} className="start-row">
            <strong>{text[id].name}</strong>
            <span>
              <Inline text={text[id].text} />
            </span>
            <CaretDown aria-hidden="true" />
          </Link>
        </li>
      ))}
    </ul>
  );
}
