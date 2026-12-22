import { Command } from '@/components/ui';

const lines = 4147;
const columns = 12;
const height = Math.ceil(lines / columns);
const hit = 761;
const column = Math.floor(hit / height);

/** One real test log drawn whole, a pixel for each character, with the one line that explains the failure. */
export function LogLines() {
  return (
    <section className="log" aria-labelledby="log-title">
      <div className="words">
        <h2 id="log-title">4,147 lines of log. One is the cause.</h2>
        <p>This is a whole log of our own Go tests, one pixel for each character, with a test we broke on purpose. Mitoshi reads the log for you and keeps the line that says why.</p>
      </div>
      <div className="log-sheet" aria-hidden="true" style={{ '--lines': height } as React.CSSProperties}>
        {Array.from({ length: columns }, (_, i) => (
          <span key={i} style={{ '--at': i } as React.CSSProperties}>
            {i === column && <i style={{ '--hit': `${(((hit % height) / height) * 100).toFixed(2)}%` } as React.CSSProperties} />}
          </span>
        ))}
      </div>
      <div className="log-found">
        <h3>TestFixtureShardImbalance failed</h3>
        <p>
          <code>
            <Command text="detect_test.go:73: macos ratio = 2.16, want 2.61 +- 0.01" />
          </code>
        </p>
        <p>
          Run the test alone with{' '}
          <code>
            <Command text="go test -run '^TestFixtureShardImbalance$' -count=1 -race" />
          </code>
        </p>
      </div>
    </section>
  );
}
