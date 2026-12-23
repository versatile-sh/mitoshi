import { StepGlyph } from '@/components/run-icons';
import { Legend, percent, Row } from '@/components/run-rows';
import { useText } from '@/lib/text';
import { clock, lengthOf, slowJob, slowShare, slowStep, wall } from '../../src/run';

const whole = lengthOf(slowJob);
const at = (second: number) => percent(second - slowJob.start, whole);

/** The slowest job opened: every step with its name and its time, and the one that takes nearly all of it. */
export function SlowStep() {
  const { slow: text, run } = useText();
  return (
    <section id="step" className="slow-step" aria-labelledby="step-title">
      <div className="words">
        <h2 id="step-title">{text.title}</h2>
        <p>{text.text(clock(lengthOf(slowStep)), clock(whole), clock(slowStep.start - slowJob.start))}</p>
      </div>
      <figure>
        <figcaption>{text.steps}</figcaption>
        <ol className="rows">
          {slowJob.steps.map((step) => {
            const big = step === slowStep;
            const time = clock(lengthOf(step));
            return (
              <Row key={step.id} icon={<StepGlyph id={step.id} />} name={run.steps[step.id]} time={!big && time} from={at(step.start)} to={at(step.end)} big={big}>
                <i className={step.kind} style={{ left: at(step.start), width: percent(lengthOf(step), whole) }}>
                  {big && (
                    <>
                      <b>{time}</b> <span>{text.share(slowShare(whole), slowShare(wall))}</span>
                    </>
                  )}
                </i>
                {big && <i className="bad" style={{ right: percent(slowJob.end - step.end, whole) }} />}
              </Row>
            );
          })}
        </ol>
        <Legend of={['ready', 'work', 'bad']} />
      </figure>
    </section>
  );
}
