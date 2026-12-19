import type { ReactNode } from 'react';
import { Screen, StateIcon } from '@/components/ui';
import { alertRules, dashboardVariables, defaultBranchLanes, durationSeries, failureAlert, failureRateSeries, statPanels, type Tone } from '@/lib/stack';

type Series = { name: string; style: 'solid' | 'dashed' | 'dotted'; points: readonly number[] };

const plot = { width: 200, height: 104, left: 30, top: 8 } as const;
const labelGap = 12;
const days = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];

function path(points: readonly number[], min: number, max: number, width: number, height: number): string {
  return points.map((value, i) => `${i === 0 ? 'M' : 'L'}${((i / (points.length - 1)) * width).toFixed(1)} ${(height - ((value - min) / (max - min)) * height).toFixed(1)}`).join(' ');
}

function Panel({ title, metric, children, className = '' }: { title: string; metric: string; children: ReactNode; className?: string }) {
  return (
    <section className={`gp-panel ${className}`}>
      <header className="gp-head">
        <p className="gp-title">{title}</p>
        <code className="gp-metric">{metric}</code>
      </header>
      {children}
    </section>
  );
}

function Lines({ label, series, min = 0, max, ticks, unit, limit }: { label: string; series: readonly Series[]; min?: number; max: number; ticks: number[]; unit: string; limit?: { value: number; label: string } }) {
  const y = (value: number) => plot.top + plot.height - ((value - min) / (max - min)) * plot.height;
  const ends = series.map((s) => ({ name: s.name, y: y(s.points[s.points.length - 1]!) })).sort((a, b) => a.y - b.y);
  ends.forEach((end, i) => {
    if (i > 0 && end.y - ends[i - 1]!.y < labelGap) end.y = ends[i - 1]!.y + labelGap;
  });
  return (
    <svg viewBox="0 0 320 150" className="gp-chart" role="img" aria-label={label}>
      {ticks.map((tick) => (
        <g key={tick}>
          <line x1={plot.left} x2={plot.left + plot.width} y1={y(tick)} y2={y(tick)} className="gp-grid" />
          <text x={plot.left - 6} y={y(tick) + 4} textAnchor="end" className="gp-text">
            {tick}
            {unit}
          </text>
        </g>
      ))}
      {days.map((day, i) => (
        <text key={day} x={plot.left + (i / (days.length - 1)) * plot.width} y={plot.top + plot.height + 18} textAnchor="middle" className="gp-text">
          {day}
        </text>
      ))}
      {limit ? (
        <g>
          <line x1={plot.left} x2={plot.left + plot.width} y1={y(limit.value)} y2={y(limit.value)} className="gp-limit" />
          <text x={plot.left + plot.width} y={y(limit.value) - 5} textAnchor="end" className="gp-text gp-text-danger">
            {limit.label}
          </text>
        </g>
      ) : null}
      {series.map((s) => (
        <g key={s.name} transform={`translate(${plot.left} ${plot.top})`}>
          <path d={path(s.points, min, max, plot.width, plot.height)} className={`gp-line gp-line-${s.style}`} />
        </g>
      ))}
      {ends.map((end) => (
        <text key={end.name} x={plot.left + plot.width + 6} y={end.y + 4} className="gp-text gp-text-label">
          {end.name}
        </text>
      ))}
    </svg>
  );
}

function Stat({ title, value, unit, change, tone, metric, points }: { title: string; value: string; unit: string; change: string; tone: Tone; metric: string; points: readonly number[] }) {
  const min = Math.min(...points);
  const max = Math.max(...points);
  return (
    <Panel title={title} metric={metric} className="gp-stat">
      <p className="gp-value" data-tone={tone}>
        {value}
        {unit ? <small>{unit}</small> : null}
      </p>
      <p className="gp-change">{change}</p>
      <svg viewBox="0 0 100 24" className="gp-spark" aria-hidden="true" preserveAspectRatio="none">
        <path d={path(points, min - (max - min) * 0.2, max, 100, 24)} className="gp-spark-line" data-tone={tone} />
      </svg>
    </Panel>
  );
}

/** The fleet dashboard of deploy/grafana drawn in sample data, every state told by colour, icon and word. */
export function GrafanaPanel() {
  return (
    <Screen title="Grafana · Mitoshi CI fleet · last 7 days" className="gp">
      <ul className="gp-vars" aria-label="Dashboard variables">
        {dashboardVariables.map((v) => (
          <li key={v.name}>
            <span>{v.name}</span>
            <strong>{v.value}</strong>
          </li>
        ))}
      </ul>
      <div className="gp-stats">
        {statPanels.map((panel) => (
          <Stat key={panel.title} {...panel} />
        ))}
      </div>
      <div className="gp-row">
        <Panel title="Failure rate by repository" metric="mitoshi_ci_runs_total">
          <Lines label="Failure rate by repository over seven days. demo-api reaches 31 percent, above the 30 percent alert line, and ends at 24 percent. demo-web stays near 8 percent and demo-worker near 3 percent." series={failureRateSeries} max={45} ticks={[0, 15, 30, 45]} unit="%" limit={{ value: failureAlert, label: 'alert at 30%' }} />
        </Panel>
        <Panel title="Default branch red or green" metric="mitoshi_ci_default_branch_red">
          <ul className="gp-lanes">
            {defaultBranchLanes.map((lane) => (
              <li key={lane.name} className="gp-lane">
                <span className="gp-lane-name">{lane.name}</span>
                <span className="gp-track">
                  {lane.red.map((span) => (
                    <span key={span.from} className="gp-red" style={{ '--from': span.from, '--to': span.to } as React.CSSProperties} />
                  ))}
                </span>
                <span className="gp-lane-sum">{lane.summary}</span>
              </li>
            ))}
          </ul>
          <ul className="gp-legend">
            <li>
              <StateIcon state="passed" label="" /> Green
            </li>
            <li>
              <StateIcon state="failed" label="" /> Red (hatched)
            </li>
          </ul>
        </Panel>
      </div>
      <div className="gp-row">
        <Panel title="Run duration p50 and p95" metric="mitoshi_ci_run_duration_seconds_bucket">
          <Lines label="Run duration over seven days. The p50 stays near 32 minutes and the p95 between 34 and 41 minutes." series={durationSeries} min={20} max={45} ticks={[20, 30, 40]} unit="m" />
        </Panel>
        <Panel title="Alert rules" metric="folder Mitoshi · group mitoshi-ci">
          <ul className="gp-rules">
            {alertRules.map((rule) => (
              <li key={rule.name} className="gp-rule" data-state={rule.state}>
                <StateIcon state={rule.state} label="" />
                <span className="gp-rule-body">
                  <code>{rule.name}</code>
                  <span>{rule.detail}</span>
                </span>
                <strong className="gp-rule-state">{rule.label}</strong>
              </li>
            ))}
          </ul>
        </Panel>
      </div>
    </Screen>
  );
}
