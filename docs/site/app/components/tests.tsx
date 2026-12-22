import { Shot } from '@/components/shot';
import { Link } from '@/components/site-link';
import { docRoutes } from '../../src/nav';

/** A failed browser test opened beside its list, with the page it expected and the page it got. */
export function Tests() {
  return (
    <section id="tests" className="scene tests" aria-labelledby="tests-title">
      <div className="words">
        <h2 id="tests-title">See what the browser saw.</h2>
        <p>The page a test expected beside the page it got, with the video, the trace and a replay, from the artifacts your workflow already uploads.</p>
        <p>
          For Playwright, Cypress, Go, pytest, Jest, Vitest, Java, .NET, Rust and more. <Link to={docRoutes.tests}>See how to connect them</Link>. The picture shows sample tests.
        </p>
      </div>
      <Shot id="test" alt="A list of three tests that broke. The first one is open: it failed in three attempts, and the page it expected stands beside the page it got, where one product sits lower and costs more." />
    </section>
  );
}
