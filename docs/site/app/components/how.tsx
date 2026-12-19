import { useState } from 'react';
import { AppWindow, Cpu, Database, HardDrives, Laptop, type Icon } from '@/components/marks';
import { ProductShot } from '@/components/product-shot';
import { SectionHead } from '@/components/ui';
import { how } from '@/lib/copy';

type Node = (typeof how.steps)[number]['node'];

const lit: Record<Node, string[]> = {
  runner: ['runner'],
  server: ['runner', 'relay', 'github', 'pull', 'server'],
  store: ['github', 'pull', 'server', 'db', 'store'],
  portal: ['server', 'db', 'store', 'view', 'portal'],
  agent: ['github', 'local', 'agent', 'ask', 'client'],
};

const marks: Record<Node, Icon> = { runner: Cpu, server: HardDrives, store: Database, portal: AppWindow, agent: Laptop };

/** The data path as one diagram and a step list: select a step to light its nodes, and the last step reveals the optional AI client. */
export function How() {
  const [step, setStep] = useState(0);
  const current = how.steps[step]!;
  const on = (name: string) => (lit[current.node].includes(name) ? 'on' : '');
  return (
    <section id="how" className="section" aria-labelledby="how-title">
      <div className="frame">
        <SectionHead id="how-title" title={how.title} lead={how.lead} />
        <div className="how">
          <figure className="how-figure">
            <svg viewBox="0 0 720 330" className="diagram" role="img" aria-label="Data path. A runner with the sampler sends readings to the team server. The server also reads run data from GitHub, stores it in Postgres and serves the portal. These sit inside your company boundary. On your own machine, the CLI, terminal dashboard and MCP server read from GitHub, and an AI client connects to the MCP server only if you choose.">
              <defs>
                <marker id="how-arrow" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto">
                  <path d="M0 0 8 4 0 8Z" className="dg-arrow" />
                </marker>
              </defs>

              <rect x="262" y="6" width="452" height="232" className="dg-boundary" />
              <text x="278" y="28" className="dg-boundary-label">
                Your company boundary
              </text>

              <g className={`dg-edge ${on('relay')}`}>
                <path d="M158 88H290" markerEnd="url(#how-arrow)" />
                <circle cx="158" cy="88" r="3.5" className="dg-dot" />
              </g>
              <g className={`dg-edge ${on('pull')}`}>
                <path d="M120 168V143H224V112H290" markerEnd="url(#how-arrow)" />
                <text x="126" y="137" className="dg-edge-label">
                  API and webhook
                </text>
              </g>
              <g className={`dg-edge ${on('db')}`}>
                <path d="M370 124V178" markerEnd="url(#how-arrow)" />
              </g>
              <g className={`dg-edge ${on('view')}`}>
                <path d="M452 94H540" markerEnd="url(#how-arrow)" />
              </g>

              <g className={`dg-node ${on('runner')}`}>
                <rect x="8" y="58" width="150" height="60" />
                <text x="22" y="84" className="dg-title">
                  Runner
                </text>
                <text x="22" y="102" className="dg-sub">
                  sampler, every 2 s
                </text>
              </g>
              <g className={`dg-node ${on('github')}`}>
                <rect x="8" y="168" width="150" height="60" />
                <text x="22" y="194" className="dg-title">
                  GitHub
                </text>
                <text x="22" y="212" className="dg-sub">
                  runs, jobs, logs
                </text>
              </g>
              <g className={`dg-node ${on('server')}`}>
                <rect x="290" y="64" width="162" height="60" />
                <text x="304" y="90" className="dg-title">
                  Team server
                </text>
                <text x="304" y="108" className="dg-sub">
                  ingest, access rules
                </text>
              </g>
              <g className={`dg-node ${on('store')}`}>
                <rect x="290" y="178" width="162" height="48" />
                <text x="304" y="206" className="dg-title">
                  Postgres
                </text>
              </g>
              <g className={`dg-node ${on('portal')}`}>
                <rect x="540" y="64" width="162" height="60" />
                <text x="554" y="90" className="dg-title">
                  Portal
                </text>
                <text x="554" y="108" className="dg-sub">
                  steps, findings, history
                </text>
              </g>

              <g className={`dg-edge ${on('local')}`}>
                <path d="M146 228V288H290" markerEnd="url(#how-arrow)" />
              </g>
              <g className={`dg-edge dg-optional ${on('ask')}`}>
                <path d="M452 288H540" markerEnd="url(#how-arrow)" />
              </g>

              <text x="8" y="262" className="dg-boundary-label">
                Your machine
              </text>
              <g className={`dg-node ${on('agent')}`}>
                <rect x="290" y="260" width="162" height="56" />
                <text x="304" y="285" className="dg-title">
                  CLI, TUI, MCP
                </text>
                <text x="304" y="302" className="dg-sub">
                  read GitHub directly
                </text>
              </g>
              <g className={`dg-node dg-optional ${on('client')}`}>
                <rect x="540" y="260" width="162" height="56" />
                <text x="554" y="285" className="dg-title">
                  AI client
                </text>
                <text x="554" y="302" className="dg-sub">
                  optional, read-only
                </text>
              </g>
            </svg>
          </figure>
          <ol className="how-steps">
            {how.steps.map((s, i) => {
              const Mark = marks[s.node];
              return (
                <li key={s.node}>
                  <button type="button" className="how-step" aria-pressed={i === step} onClick={() => setStep(i)}>
                    <span className="how-step-label card-title">
                      <Mark className="card-icon" />
                      {s.label}
                    </span>
                    <span className="how-step-text">{s.text}</span>
                  </button>
                </li>
              );
            })}
          </ol>
        </div>
        <ProductShot id="runner" sizes="(min-width: 76rem) 1216px, 100vw" className="shot-after" />
      </div>
    </section>
  );
}
