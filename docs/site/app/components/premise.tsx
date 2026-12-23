import { Link } from '@/components/site-link';
import { useText } from '@/lib/text';
import { docRoutes } from '../../src/nav';

const proof = [
  ['yours', docRoutes.enterprise],
  ['reads', docRoutes.securityModel],
  ['numbers', docRoutes.diagnosis],
  ['stack', docRoutes.tests],
  ['agents', docRoutes.agents],
] as const;

/** Why Mitoshi exists, and the five things it holds to, each with the page that shows it. */
export function Premise() {
  const { known, added, principles } = useText().premise;
  return (
    <section id="why-mitoshi" className="premise" aria-labelledby="premise-title">
      <h2 id="premise-title">
        <span>{known}</span> {added}
      </h2>
      <ul>
        {proof.map(([id, to]) => {
          const { name, text, more } = principles[id];
          return (
            <li key={id}>
              <h3>{name}</h3>
              <p>
                {text} <Link to={to}>{more}</Link>.
              </p>
            </li>
          );
        })}
      </ul>
    </section>
  );
}
