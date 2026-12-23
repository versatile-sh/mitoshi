import { Shot } from '@/components/shot';
import { Link } from '@/components/site-link';
import { useText } from '@/lib/text';
import { docRoutes } from '../../src/nav';

/** A failed browser test opened beside its list, with the page it expected and the page it got. */
export function Tests() {
  const text = useText().saw;
  return (
    <section id="tests" className="scene" aria-labelledby="tests-title">
      <div className="words">
        <h2 id="tests-title">{text.title}</h2>
        <p>
          {text.text} {text.tools} <Link to={docRoutes.tests}>{text.more}</Link>.
        </p>
      </div>
      <Shot id="test" alt={text.view} />
    </section>
  );
}
