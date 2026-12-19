import { GitBranch, GitCommitHorizontal, Timer, Check, Clock3, Workflow } from 'lucide-react';
import { Mark } from '@/components/logo';

const jobs = [
  { name: 'Setup', start: 0, duration: '24s', status: 'success', steps: [4, 6] },
  { name: 'Lint', start: 10, duration: '48s', status: 'success', steps: [6, 14] },
  { name: 'Build', start: 10, duration: '1m 36s', status: 'success', steps: [10, 24, 6] },
  { name: 'Unit tests', start: 10, duration: '2m 12s', status: 'running', steps: [7, 13, 35] },
  { name: 'Integration', start: 50, duration: '36s', status: 'running', steps: [6, 9] },
  { name: 'Deploy', start: 65, duration: 'Queued', status: 'queued', steps: [] },
] as const;

function RunningStatus() {
  return (
    <svg className="mock-status-spin" viewBox="0 0 16 16" fill="none" aria-hidden="true">
      <circle cx="8" cy="8" r="5.5" stroke="currentColor" strokeOpacity=".25" strokeWidth="1.75" />
      <path d="M8 2.5a5.5 5.5 0 015.5 5.5" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" />
    </svg>
  );
}

const statusIcon = { success: Check, running: RunningStatus, queued: Clock3 };

const cpu =
  '0,48 7,44 11,46 17,40 23,43 27,32 30,35 36,15 40,28 46,22 53,33 60,29 66,36 71,18 77,23 82,21 87,26 94,10 98,16 102,9 108,19 114,22 119,16 126,41 130,36 136,40 142,31 149,34 154,13 161,21 167,10 172,16 177,15 183,22 190,15 196,31 201,26 207,34 211,25 216,27 220,9 224,15 230,6 237,17 241,13 246,19 252,14 260,16';
const ram =
  '0,52 13,51 18,47 31,48 35,43 44,44 54,37 64,38 68,34 77,36 83,34 90,27 97,25 112,27 119,22 127,24 135,21 139,33 148,34 153,30 161,30 174,27 182,25 188,26 193,20 200,22 207,17 216,18 223,13 230,16 236,14 243,17 251,13 260,12';

function Usage({ label, value, points, id }: { label: string; value: string; points: string; id: string }) {
  return (
    <div className={`usage ${id}`}>
      <p>
        {label} <strong>{value}</strong>
      </p>
      <svg viewBox="0 0 260 60" preserveAspectRatio="none" aria-hidden="true">
        <defs>
          <linearGradient id={id} x2="0" y2="1">
            <stop stopColor="currentColor" stopOpacity=".42" />
            <stop offset="1" stopColor="currentColor" stopOpacity=".02" />
          </linearGradient>
        </defs>
        <path d="M0 15H260M0 35H260M0 55H260" stroke="currentColor" opacity=".16" strokeDasharray="3 3" />
        <polygon points={`0,60 ${points} 260,60`} fill={`url(#${id})`} />
        <polyline points={points} stroke="currentColor" fill="none" strokeWidth="2" strokeLinejoin="round" vectorEffect="non-scaling-stroke" />
      </svg>
    </div>
  );
}

/** A four-minute timeline with parallel jobs and per-step segments. */
export function LiveRun() {
  return (
    <figure className="live-run" id="tour" aria-label="Run 184, unit and integration tests in progress">
      <figcaption>
        <Mark /> platform / api <span> / </span> Actions
      </figcaption>
      <div className="run-content">
        <div className="run-title">
          <Workflow aria-hidden="true" /> CI pipeline <span>#184</span>
          <small>
            <Timer aria-hidden="true" /> 2m 36s
          </small>
        </div>
        <div className="run-meta">
          <GitBranch aria-hidden="true" /> feat/auth <GitCommitHorizontal aria-hidden="true" /> 8c2f41a
        </div>
        <div className="timeline">
          <div className="axis">
            {['0s', '1m', '2m', '3m', '4m'].map((time) => (
              <span key={time}>{time}</span>
            ))}
          </div>
          {jobs.map(({ name, status, duration, start, steps }) => {
            const Status = statusIcon[status];
            return (
              <div className={`job ${status}`} key={name}>
                <span>
                  <Status aria-hidden="true" />
                  <span className="sr-only">{status} </span>
                  {name}
                </span>
                <svg viewBox="0 0 100 12" preserveAspectRatio="none" aria-hidden="true">
                  {steps.map((width, i) => (
                    <rect
                      key={i}
                      x={start + steps.slice(0, i).reduce<number>((sum, n) => sum + n, 0)}
                      y="1"
                      width={width - 0.65}
                      height="10"
                      rx=".85"
                      fill="currentColor"
                    />
                  ))}
                </svg>
                <small>{duration}</small>
              </div>
            );
          })}
        </div>
        <div className="usage-grid">
          <Usage label="CPU" value="74%" points={cpu} id="cpu" />
          <Usage label="Memory" value="3.2 GB" points={ram} id="ram" />
        </div>
      </div>
    </figure>
  );
}
