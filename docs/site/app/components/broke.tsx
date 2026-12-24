import { Shot } from '@/components/shot';
import { Link } from '@/components/site-link';
import { useText } from '@/lib/text';
import { docRoutes } from '../../src/nav';

/** The one test that broke, as the dashboard shows it: the page it expected beside the page it got. */
export function Broke() {
  const text = useText().broke;
  return (
    <section id="why" className="broke" aria-labelledby="broke-title">
      <div className="words">
        <h2 id="broke-title">{text.title}</h2>
        <p>
          {text.text} <Link to={docRoutes.diagnosis}>{text.more}</Link>.
        </p>
      </div>
      <Shot id="test" alt={text.view} />
    </section>
  );
}
