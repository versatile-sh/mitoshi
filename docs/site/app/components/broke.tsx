import { jobIcons } from '@/components/run-icons';
import { Link } from '@/components/site-link';
import { useText } from '@/lib/text';
import { docRoutes } from '../../src/nav';
import { browserTests, jobs, slowJob } from '../../src/run';

const followed = jobs.filter((job) => job.result !== 'passed' && job.id !== slowJob.id);

/** The one test that broke, with the lines of the log that say why, and under it the two jobs that only followed. */
export function Broke() {
  const { broke: text, run } = useText();
  const Glyph = jobIcons[slowJob.id];
  return (
    <section id="why" className="broke" aria-labelledby="broke-title">
      <div className="words">
        <h2 id="broke-title">{text.title}</h2>
        <p>
          {text.text} <Link to={docRoutes.diagnosis}>{text.more}</Link>.
        </p>
      </div>
      <div className="cause">
        <p className="row-name">
          <Glyph /> {run.jobs[slowJob.id]}
        </p>
        <div>
          <p>{text.count(browserTests.broken, browserTests.all)}</p>
          <h3>{text.test}</h3>
          <dl>
            <div>
              <dt>{text.expected}</dt>
              <dd>{text.confirmed}</dd>
            </div>
            <div>
              <dt>{text.received}</dt>
              <dd>{text.declined}</dd>
            </div>
          </dl>
        </div>
      </div>
      <ul className="followed">
        {followed.map(({ id }) => {
          const Followed = jobIcons[id];
          return (
            <li key={id}>
              <p className="row-name">
                <Followed /> {run.jobs[id]}
              </p>
              <p>{id === 'preview' ? text.skipped : text.red}</p>
            </li>
          );
        })}
      </ul>
    </section>
  );
}
