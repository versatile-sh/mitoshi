import { Shot } from '@/components/shot';
import { Link } from '@/components/site-link';
import { docRoutes } from '../../src/nav';

/** The canvas of the same run: two red checks and, one step before them, the shard that made them fail. */
export function Cause() {
  return (
    <section id="why" className="scene cause" aria-labelledby="cause-title">
      <div className="words">
        <h2 id="cause-title">The red check is not the cause.</h2>
        <p>
          The canvas shows which job waits for which. Both red checks only report on portability, and there one shard ran into its limit. <Link to={docRoutes.diagnosis}>How a failure is read</Link>.
        </p>
      </div>
      <Shot id="canvas" alt="The jobs of the run and what each one waits for. The portability group holds a shard that was stopped after 30m 29s; the two portability-check jobs behind it are red." />
      <div className="verdict">
        <h3>Job exceeded its time limit</h3>
        <p>It ran 1829 s against a limit of 1800 s. Find the slowest step in the step view and fix it; raise timeout-minutes only if the work is legitimately long.</p>
      </div>
      <div className="verdict">
        <h3>Gate failed because portability (macos-15-intel) failed</h3>
        <p>This job only reports the result of the jobs it waits for; its own log holds no cause. Rerunning it alone changes nothing.</p>
      </div>
    </section>
  );
}
