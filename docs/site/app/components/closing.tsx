import { Signal, StartLinks } from '@/components/hero';
import { ArrowRight } from '@/components/icons';
import { Link } from '@/components/site-link';
import { docRoutes } from '../../src/nav';

/** Start locally, deploy a team server or browse the documentation. */
export function Closing() {
  return (
    <section className="closing" id="start">
      <Signal />
      <div className="frame">
        <h2>Follow your next run.</h2>
        <StartLinks />
        <Link className="text-link" to={docRoutes.home}>
          Read the docs <ArrowRight />
        </Link>
      </div>
    </section>
  );
}
