import { Shot } from '@/components/shot';
import { screens, type Screen } from '@/lib/shot-files';
import { useText } from '@/lib/text';
import { clock, everyTest, jobOf, lengthOf, slowJob, slowShare, slowStep, wall } from '../../src/run';

const names: Record<Screen, string> = { pipeline: 'Pipeline', failures: 'Failures', insights: 'Insights', tests: 'Tests', home: 'Home' };

const { start, free } = jobOf('api');

/** The dashboard itself: five of its screens in one window, chosen by a row of tabs that works before any script runs. */
export function System() {
  const text = useText().system;
  const says: Record<Screen, string> = {
    ...text.says,
    pipeline: text.says.pipeline(clock(lengthOf(slowJob)), clock(wall), clock(start - free)),
    insights: text.says.insights(clock(lengthOf(slowStep)), clock(lengthOf(slowJob)), slowShare(lengthOf(slowJob))),
    tests: text.says.tests(everyTest.all, everyTest.before),
  };
  return (
    <section id="system" className="system" aria-labelledby="system-title">
      <div className="words">
        <h2 id="system-title">{text.title}</h2>
        <p>{text.text}</p>
      </div>
      <fieldset className="views">
        <legend className="sr-only">{text.choose}</legend>
        <div className="view-tabs">
          {screens.map((id, index) => (
            <label key={id}>
              <input type="radio" name="view" value={id} defaultChecked={index === 0} />
              {names[id]}
            </label>
          ))}
        </div>
        <div className="view-says">
          {screens.map((id) => (
            <p key={id} data-view={id}>
              {says[id]}
            </p>
          ))}
        </div>
        <div className="window">
          {screens.map((id) => (
            <div key={id} className="view" data-view={id}>
              <Shot id={id} alt={text.views[id]} />
            </div>
          ))}
        </div>
      </fieldset>
    </section>
  );
}
