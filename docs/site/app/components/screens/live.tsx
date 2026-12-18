import { useState } from 'react';
import { Screen, StateIcon } from '@/components/ui';
import { checks, clock, elapsedNow, jobMinutes, jobSeconds, pullRequest, runTestsProgress, share, stepsOfShard3 } from '@/lib/sample';

const before = (index: number) => stepsOfShard3.slice(0, index).reduce((sum, s) => sum + s.seconds, 0);

/** Pull requests, live runs: PR #42 with its checks, and the steps of the open job with their share of it. */
export function LiveScreen() {
  const [selected, setSelected] = useState(stepsOfShard3.length - 1);
  const step = stepsOfShard3[selected]!;
  const sofar = step.state === 'running' ? elapsedNow - before(selected) : step.seconds;
  return (
    <Screen title="Pull requests › Live runs">
      <div className="live">
        <div className="live-pr">
          <p className="pr-title">
            <span className="pr-number">#{pullRequest.number}</span> {pullRequest.title}
          </p>
          <p className="pr-meta">
            {pullRequest.head} into {pullRequest.base}
          </p>
          <ul className="checks">
            {checks.map((c) => (
              <li key={c.id} className="check" data-state={c.state}>
                <StateIcon state={c.state} />
                <span className="check-name">{c.name}</span>
                <span className="check-time">{c.state === 'running' ? `${clock(c.seconds)} so far` : clock(c.seconds)}</span>
              </li>
            ))}
          </ul>
        </div>
        <div className="live-job">
          <p className="live-job-title">
            Run #{pullRequest.run} · {pullRequest.workflow} · Tests, shard 3
          </p>
          <ol className="steps" aria-label="Steps of the job">
            {stepsOfShard3.map((s, i) => (
              <li key={s.name}>
                <button type="button" className="step" aria-pressed={i === selected} data-state={s.state} onClick={() => setSelected(i)}>
                  <StateIcon state={s.state === 'done' ? 'passed' : s.state} />
                  <span className="step-name">{s.name}</span>
                  <span className="step-time">{s.state === 'running' ? `${clock(elapsedNow - before(i))}…` : clock(s.seconds)}</span>
                  <span className="step-share">{share(s.seconds)}%</span>
                  <span className="step-bar" aria-hidden="true">
                    <span className={s.state === 'running' ? 'step-fill step-fill-running' : 'step-fill'} style={{ '--w': s.seconds / jobSeconds } as React.CSSProperties} />
                  </span>
                </button>
              </li>
            ))}
          </ol>
          <p className="step-detail" aria-live="polite">
            {step.state === 'running'
              ? `${step.name}: ${runTestsProgress}% done, ${clock(sofar)} of about ${clock(step.seconds)}, ${share(step.seconds)}% of the job. About ${clock(jobMinutes * 60 - elapsedNow)} left.`
              : `${step.name}: ${clock(step.seconds)}, ${share(step.seconds)}% of the job.`}
          </p>
        </div>
      </div>
    </Screen>
  );
}
