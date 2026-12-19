import { ArrowRight } from '@/components/icons';
import { Link } from '@/components/site-link';

const tests = [
  {
    name: 'checkout completes after payment',
    suite: 'checkout.spec.ts',
    rate: '18.2%',
    failures: '8 / 44',
    status: 'Investigate',
    history: 'ppfppfppfppfpppp',
  },
  { name: 'refreshes an expired session', suite: 'auth.spec.ts', rate: '12.5%', failures: '5 / 40', status: 'Investigate', history: 'ppppfppppfpppfpp' },
  { name: 'reconnects after connection loss', suite: 'realtime.spec.ts', rate: '9.1%', failures: '4 / 44', status: 'Quarantined', history: 'pfpppppfppppppfp' },
  { name: 'restores the selected filters', suite: 'insights.spec.ts', rate: '6.8%', failures: '3 / 44', status: 'Investigate', history: 'ppppppppfppppfpp' },
  { name: 'uploads a test report', suite: 'artifacts.spec.ts', rate: '4.5%', failures: '2 / 44', status: 'Quarantined', history: 'ppppppfppppppppp' },
];

const dailyCost = [46, 61, 52, 76, 66, 40, 31, 58, 72, 62, 86, 68, 43, 35];

/** Shows flaky-test triage, estimated runner cost and queue wait in the portal. */
export function Gallery() {
  return (
    <section className="frame insights" id="insights" aria-labelledby="insights-title">
      <div className="insights-heading">
        <p className="eyebrow">Workflow insights</p>
        <h2 id="insights-title">What keeps slowing CI down?</h2>
        <p>Look across runs for tests that flip, expensive workflows, and jobs stuck in the queue.</p>
      </div>
      <div className="insights-grid">
        <article className="insights-panel insights-flaky" aria-labelledby="insights-flaky-title">
          <div className="insights-panel-heading">
            <div>
              <h3 id="insights-flaky-title">Catch flaky tests</h3>
              <p>Find tests that fail and pass on the same commit. Quarantine known flakes to keep them out of alerts.</p>
            </div>
          </div>
          <div className="insights-table-toolbar">
            <span>
              <span className="insights-status-dot" />
              Flaky tests
            </span>
            <span>All repositories · Last 14 days</span>
          </div>
          <div className="insights-table-wrap">
            <table className="insights-table">
              <caption className="insights-sr-only">Flaky tests with flip rate, failed runs, recent outcomes and quarantine status.</caption>
              <thead>
                <tr>
                  <th scope="col">Test / suite</th>
                  <th scope="col">Flip rate</th>
                  <th scope="col">Failed / runs</th>
                  <th scope="col">Recent outcomes</th>
                  <th scope="col">Status</th>
                </tr>
              </thead>
              <tbody>
                {tests.map((test) => (
                  <tr key={test.name}>
                    <th scope="row">
                      <span>{test.name}</span>
                      <code>{test.suite}</code>
                    </th>
                    <td className="insights-rate">{test.rate}</td>
                    <td>{test.failures}</td>
                    <td>
                      <div
                        className="insights-outcomes"
                        role="img"
                        aria-label={`${test.history.split('f').length - 1} failed and ${test.history.split('p').length - 1} passed in the last 16 runs`}
                      >
                        {Array.from(test.history, (outcome, index) => (
                          <span key={`${test.name}-${index}`} data-outcome={outcome} aria-hidden="true" />
                        ))}
                      </div>
                    </td>
                    <td>
                      <span className={`mock-badge ${test.status === 'Quarantined' ? 'mock-badge-accent' : 'mock-badge-warn'}`}>
                        {test.status}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="insights-table-footer">
            <Link className="text-link" to="/docs/concepts/concepts#flaky-tests-and-quarantine">
              How quarantine works <ArrowRight />
            </Link>
            <span className="insights-legend">
              <span className="insights-key insights-key-success">Passed</span>
              <span className="insights-key insights-key-failure">Failed</span>
            </span>
          </div>
        </article>
        <article className="insights-panel" aria-labelledby="insights-cost-title">
          <div className="insights-panel-heading">
            <div>
              <h3 id="insights-cost-title">Track runner costs</h3>
              <p>Compare estimated spend by runner class using billable minutes and your configured rates.</p>
            </div>
          </div>
          <div className="insights-chart-meta">
            <span>
              Estimated cost{' '}
              <strong>
                $37.90 <small>USD</small>
              </strong>
            </span>
            <span className="insights-period">Last 14 days</span>
          </div>
          <svg className="insights-chart" viewBox="0 0 460 190" role="img" aria-labelledby="insights-cost-chart-title insights-cost-chart-desc">
            <title id="insights-cost-chart-title">Estimated daily runner cost</title>
            <desc id="insights-cost-chart-desc">
              Fourteen days of estimated runner costs, with higher spending on weekdays. Linux, Windows and macOS costs are stacked by day.
            </desc>
            <g className="insights-chart-grid">
              <path d="M40 20H448M40 62H448M40 104H448M40 146H448" />
            </g>
            <g className="insights-chart-label">
              <text x="4" y="24">
                $6
              </text>
              <text x="4" y="66">
                $4
              </text>
              <text x="4" y="108">
                $2
              </text>
              <text x="4" y="150">
                $0
              </text>
              <text x="40" y="175">
                Dec 02
              </text>
              <text x="220" y="175">
                Dec 08
              </text>
              <text x="402" y="175">
                Dec 15
              </text>
            </g>
            {dailyCost.map((height, index) => (
              <g key={`day-${index}`}>
                <rect className="insights-cost-linux" x={46 + index * 29} y={146 - height} width="18" height={height * 0.6} rx="2" />
                <rect className="insights-cost-windows" x={46 + index * 29} y={146 - height * 0.4} width="18" height={height * 0.25} />
                <rect className="insights-cost-macos" x={46 + index * 29} y={146 - height * 0.15} width="18" height={height * 0.15} />
              </g>
            ))}
          </svg>
          <div className="insights-legend">
            <span className="insights-key insights-key-linux">Linux</span>
            <span className="insights-key insights-key-windows">Windows</span>
            <span className="insights-key insights-key-macos">macOS</span>
          </div>
          <Link className="text-link" to="/docs/guides/ci-cost">
            How costs are estimated <ArrowRight />
          </Link>
        </article>
        <article className="insights-panel" aria-labelledby="insights-queue-title">
          <div className="insights-panel-heading">
            <div>
              <h3 id="insights-queue-title">Separate queue time from run time</h3>
              <p>Compare typical waits with the slowest 5% of jobs before adding more runners.</p>
            </div>
          </div>
          <div className="insights-chart-meta">
            <span>
              Queue wait{' '}
              <strong>
                18s <small>p50</small>
              </strong>
            </span>
            <span className="insights-period">ubuntu-latest · 14 days</span>
          </div>
          <svg className="insights-chart" viewBox="0 0 460 190" role="img" aria-labelledby="insights-queue-chart-title insights-queue-chart-desc">
            <title id="insights-queue-chart-title">Runner queue wait over fourteen days</title>
            <desc id="insights-queue-chart-desc">
              Median queue wait stays near or below 30 seconds. The 95th percentile peaks near 90 seconds and ends at 42 seconds. Solid violet is p50 and dashed
              amber is p95.
            </desc>
            <g className="insights-chart-grid">
              <path d="M40 20H448M40 62H448M40 104H448M40 146H448" />
            </g>
            <g className="insights-chart-label">
              <text x="0" y="24">
                90s
              </text>
              <text x="0" y="66">
                60s
              </text>
              <text x="0" y="108">
                30s
              </text>
              <text x="8" y="150">
                0s
              </text>
              <text x="40" y="175">
                Dec 02
              </text>
              <text x="220" y="175">
                Dec 08
              </text>
              <text x="402" y="175">
                Dec 15
              </text>
            </g>
            <path
              className="insights-queue-area"
              d="M40 118 70 122 102 112 134 120 165 110 196 102 228 115 259 108 291 116 322 113 354 118 385 112 416 120 448 121V146H40Z"
            />
            <path className="insights-queue-p95" d="M40 82 70 91 102 67 134 78 165 54 196 25 228 64 259 45 291 74 322 61 354 82 385 67 416 78 448 87" />
            <path
              className="insights-queue-p50"
              d="M40 118 70 122 102 112 134 120 165 110 196 102 228 115 259 108 291 116 322 113 354 118 385 112 416 120 448 121"
            />
            <circle className="insights-queue-end" cx="448" cy="121" r="4" />
          </svg>
          <div className="insights-legend">
            <span className="insights-key insights-key-p50">p50 queue wait</span>
            <span className="insights-key insights-key-p95">p95 queue wait</span>
          </div>
          <Link className="text-link" to="/docs/guides/portal">
            Explore the portal <ArrowRight />
          </Link>
        </article>
      </div>
    </section>
  );
}
