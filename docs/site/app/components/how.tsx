import { ArrowRight } from '@/components/icons';
import { Link } from '@/components/site-link';
import { Resources } from '@/components/screens/resources';
import { docRoutes } from '../../src/nav';

/** A step-by-step look at what the optional sampler records. */
export function How() {
  return (
    <section className="frame feature" id="how">
      <div className="feature-copy">
        <p className="eyebrow">In-job sampler</p>
        <h2>Which step ate the memory?</h2>
        <p>GitHub tells you how long a step took. Add the sampler to record CPU, memory, disk, and process activity every two seconds by default.</p>
        <Link className="text-link" to={docRoutes.sampler}>
          Add the sampler <ArrowRight />
        </Link>
      </div>
      <Resources />
    </section>
  );
}
