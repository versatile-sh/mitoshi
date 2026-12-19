import { useState } from 'react';
import { CaretDown } from '@/components/icons';
import { Screen, Segmented } from '@/components/ui';
import { divisibleMinutes, idealMinutes, jobMinutes, shards } from '@/lib/sample';

type View = 'measured' | 'even';

const views: { value: View; label: string }[] = [
  { value: 'measured', label: 'Measured lanes' },
  { value: 'even', label: 'Even split' },
];

/** Findings and run cost: the slowest shard against an even split, with the assumptions one click away and the cost of the run kept separate. */
export function FindingsScreen() {
  const [view, setView] = useState<View>('measured');
  const [why, setWhy] = useState(false);
  const even = view === 'even';
  return (
    <Screen title="Findings › Shard imbalance">
      <div className="finding">
        <div className="finding-head">
          <h3>Shard imbalance in the tests job</h3>
          <p className="finding-vs">Slowest shard against an even split of the same work.</p>
        </div>
        <dl className="finding-nums">
          <div>
            <dt>Now</dt>
            <dd>
              {jobMinutes} <span>min</span>
            </dd>
          </div>
          <div>
            <dt>Ideal</dt>
            <dd>
              {idealMinutes} <span>min</span>
            </dd>
          </div>
          <div>
            <dt>Potential saving</dt>
            <dd>
              {jobMinutes - idealMinutes} <span>min</span>
            </dd>
          </div>
        </dl>
        <div className="finding-view">
          <Segmented label="Lane lengths" value={view} options={views} onChange={setView} />
        </div>
        <ol className="finding-lanes" aria-label={even ? 'Even split: five minutes each' : 'Measured lane lengths: 4, 4, 8 and 4 minutes'}>
          {shards.map((s) => {
            const minutes = even ? idealMinutes : s.minutes;
            return (
              <li key={s.id}>
                <span className="lane-name">Shard {s.id}</span>
                <span className="finding-track">
                  <span className="finding-bar" data-slow={(!even && s.state === 'failed') || undefined} style={{ '--w': minutes / jobMinutes } as React.CSSProperties} />
                </span>
                <span className="lane-state">{minutes} min</span>
              </li>
            );
          })}
        </ol>
        <button type="button" className="disclosure" aria-expanded={why} aria-controls="finding-why" onClick={() => setWhy((v) => !v)}>
          How this estimate is made
          <CaretDown aria-hidden="true" className="chevron" data-open={why || undefined} />
        </button>
        <div id="finding-why" className="finding-why" hidden={!why}>
          <p>
            The sample assumes {divisibleMinutes} minutes of divisible test work across four identical runners with no setup cost, so an even split is {idealMinutes} minutes each. The gap is a modeled opportunity for this stage.
          </p>
          <p>Rerunning a failing test and moving work that cannot be split can change the result. Check it on comparable runs before you rely on it.</p>
        </div>
      </div>
      <div className="cost">
        <p className="cost-title">Run cost, kept separate</p>
        <p>
          Billed runner time of the tests stage is {divisibleMinutes} minutes either way, so an even split shortens the wait without changing it. Cost is an estimate: billed minutes per job at your runner rate. Mitoshi uses GitHub list prices unless you set <code className="inline-code">cost.prices</code> in <code className="inline-code">mitoshi.yaml</code>.
        </p>
      </div>
    </Screen>
  );
}
