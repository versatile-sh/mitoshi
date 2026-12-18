import { useState } from 'react';
import { Screen } from '@/components/ui';
import { button } from '@/lib/skin';
import { clock, shards } from '@/lib/sample';

const barX = 250;
const perMinute = 24;
const laneY = (index: number) => 52 + index * 58;
const centre = (index: number) => laneY(index) + 14;

/** The pipeline canvas: jobs as nodes joined by needs edges, the four shards as lanes scaled to time, and the critical path through shard 3. */
export function CanvasScreen() {
  const [trace, setTrace] = useState(true);
  const slow = shards.find((s) => s.state === 'failed')!;
  const slowEnd = barX + slow.minutes * perMinute;
  const slowCentre = centre(slow.id - 1);
  return (
    <Screen title="Pipeline canvas · run #184">
      <div className="canvas-tools">
        <button type="button" className={button({ variant: 'secondary', size: 'sm' })} aria-pressed={trace} onClick={() => setTrace((v) => !v)}>
          {trace ? 'Hide critical path' : 'Trace critical path'}
        </button>
        <ul className="legend" aria-label="Legend">
          <li>
            <span className="key key-hatch" /> Passed
          </li>
          <li>
            <span className="key key-solid" /> Failed
          </li>
          <li>
            <span className="key key-path" /> Critical path
          </li>
        </ul>
      </div>
      <div className="canvas-scroll" role="group" aria-label="Pipeline canvas, scrolls sideways on narrow screens" tabIndex={0}>
        <svg className="canvas" viewBox="0 0 680 300" role="img" aria-label="Job graph. Build feeds the tests job, which has four shards of 4, 4, 8 and 4 minutes. Lint and typecheck also feed the ci-ok gate. The critical path runs through shard 3.">
          <defs>
            <pattern id="canvas-hatch" patternUnits="userSpaceOnUse" width="5" height="5" patternTransform="rotate(45)">
              <line x1="0" y1="0" x2="0" y2="5" className="cv-hatch" />
            </pattern>
            <marker id="canvas-arrow" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto">
              <path d="M0 0 8 4 0 8Z" className="cv-arrow" />
            </marker>
            <marker id="canvas-arrow-bold" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="5" markerHeight="5" orient="auto">
              <path d="M0 0 8 4 0 8Z" className="cv-arrow-bold" />
            </marker>
          </defs>

          <g className={trace ? 'cv-edges cv-dim' : 'cv-edges'}>
            <path d="M118 144H170" markerEnd="url(#canvas-arrow)" />
            <path d="M500 144H560" markerEnd="url(#canvas-arrow)" />
            <path d="M615 64V118" markerEnd="url(#canvas-arrow)" />
            <path d="M615 222V170" markerEnd="url(#canvas-arrow)" />
          </g>

          <g className="cv-group">
            <rect x="170" y="8" width="330" height="284" className="cv-box cv-box-dashed" />
            <text x="186" y="32" className="cv-title">
              tests · 4 shards
            </text>
          </g>

          {shards.map((s, i) => {
            const failed = s.state === 'failed';
            return (
              <g key={s.id} className={trace && !failed ? 'cv-lane cv-dim' : 'cv-lane'}>
                <text x="186" y={centre(i) - 2} className="cv-label">
                  shard {s.id}
                </text>
                <text x="186" y={centre(i) + 12} className="cv-time">
                  {clock(s.minutes * 60)}
                  {failed ? ' ✕' : ''}
                </text>
                <rect x={barX} y={laneY(i)} width={s.minutes * perMinute} height="28" className={failed ? 'cv-bar cv-bar-solid' : 'cv-bar cv-bar-hatch'} />
              </g>
            );
          })}

          <g className="cv-node">
            <rect x="8" y="118" width="110" height="52" className="cv-box" />
            <text x="20" y="140" className="cv-label">
              build
            </text>
            <text x="20" y="158" className="cv-time">
              2:11
            </text>
          </g>
          <g className={trace ? 'cv-node cv-dim' : 'cv-node'}>
            <rect x="560" y="30" width="110" height="34" className="cv-box" />
            <text x="572" y="52" className="cv-label">
              lint
            </text>
            <text x="632" y="52" className="cv-time">
              1:14
            </text>
            <rect x="560" y="222" width="110" height="34" className="cv-box" />
            <text x="572" y="244" className="cv-label">
              typecheck
            </text>
            <text x="632" y="244" className="cv-time">
              0:58
            </text>
          </g>
          <g className="cv-node">
            <rect x="560" y="118" width="110" height="52" className="cv-box cv-box-gate" />
            <text x="572" y="140" className="cv-label">
              ci-ok
            </text>
            <text x="572" y="158" className="cv-time">
              gate
            </text>
          </g>

          <g className="cv-path" data-on={trace || undefined} aria-hidden={!trace}>
            <path d={`M118 144H146V${slowCentre}H${barX}`} />
            <path d={`M${slowEnd} ${slowCentre}H${slowEnd + 36}V144H560`} markerEnd="url(#canvas-arrow-bold)" />
            <rect x={barX} y={laneY(slow.id - 1)} width={slow.minutes * perMinute} height="28" className="cv-path-box" />
          </g>
        </svg>
      </div>
      <p className="canvas-caption" aria-live="polite">
        {trace ? `The run ends when shard 3 does: ${clock(slow.minutes * 60)}. The other three shards finished at ${clock(240)} and cannot move the finish time.` : 'Four shards run in parallel after build. Select Trace critical path to see which one sets the finish time.'}
      </p>
    </Screen>
  );
}
