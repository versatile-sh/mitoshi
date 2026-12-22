import type { ReactNode } from 'react'
import type { Finding } from '../../model/types'
import { SeverityBadge } from '../../ui'
import { fixOf, matterOf } from '../insights/explain'
import { FixBlock } from '../insights/parts'
import { detectorNames } from '../insights/types'
import {
  compareOf,
  detailsOf,
  findingTitle,
  isNews,
  leadOf,
  placeOf,
  readable,
  savingOf,
  type Compare,
} from './insight'

const Versus = ({ c }: { c: Compare }) => {
  const width = (v: number) => `${Math.max(1, Math.min(100, c.scale > 0 ? (100 * v) / c.scale : 0))}%`
  return (
    <figure className="versus">
      {[c.now, c.ideal].map((side, i) => (
        <div key={side.label} className="versus-row">
          <span className="versus-label">{side.label}</span>
          <span className="versus-track" aria-hidden>
            <span
              className={i === 0 ? 'versus-fill is-now' : 'versus-fill'}
              style={{ inlineSize: width(side.v) }}
            />
          </span>
          <span className="versus-value mono">{side.text}</span>
        </div>
      ))}
      {c.verdict ? <figcaption className="versus-verdict">{c.verdict}</figcaption> : null}
    </figure>
  )
}

const Line = ({ name, children }: { name: string; children: ReactNode }) => (
  <>
    <dt>{name}</dt>
    <dd>{children}</dd>
  </>
)

const POSITION: ReadonlySet<string> = new Set(['line', 'log_line', 'excerpt_lines'])

const sentence = (text: string): string => text.charAt(0).toUpperCase() + text.slice(1)

const wordsOf = (c: Compare | null): string =>
  c ? [c.now.text, c.ideal.text, c.verdict].filter(Boolean).join(' ') : ''

/** What a finding says, each figure once: what happened, the value against its mark, what to do and why, then the numbers and the check behind it. */
export const FindingBody = ({ f, repo }: { f: Finding; repo: string }) => {
  const compare = compareOf(f)
  const shown = `${findingTitle(f)} ${wordsOf(compare)}`
  const lead = leadOf(f)
  const said = `${shown} ${lead}`
  const { path: chain, ...others } = f.untrusted ?? {}
  const fix = fixOf({ ...f, untrusted: others }, { repo })
  const matter = matterOf(f)
  const saving = savingOf(f)
  const numbers = detailsOf(f).filter((d) => !POSITION.has(d.key) && isNews(d.value, said))
  const rule = readable(f.rule ?? '')
  const basis = readable(f.vs.replace(/;?\s*rule:.*$/, ''))
  return (
    <div className="finding">
      <p className="finding-facts">
        <SeverityBadge severity={f.severity} />
        {saving ? <b>{sentence(saving)}</b> : null}
        {chain ? null : <span className="finding-where">{placeOf(f)}</span>}
        {f.confidence ? <span>{sentence(f.confidence)} confidence</span> : null}
        {f.provisional ? <span>May change: the run is still going</span> : null}
      </p>
      {lead && isNews(lead, shown) ? <p className="finding-lead">{lead}</p> : null}
      {compare ? <Versus c={compare} /> : null}
      <dl className="finding-lines">
        {chain ? <Line name="Jobs, in order">{placeOf(f)}</Line> : null}
        {f.action.text || fix ? (
          <Line name="What to do">
            {f.action.text ? <p>{readable(f.action.text)}</p> : null}
            {fix ? <FixBlock fix={fix} /> : null}
          </Line>
        ) : null}
        {matter ? <Line name="Why it matters">{matter}</Line> : null}
        {numbers.length ? (
          <Line name="Also measured">
            <ul className="finding-numbers">
              {numbers.map((d) => (
                <li key={d.key}>
                  <span>{d.label}</span>
                  <span className="mono">{d.value}</span>
                </li>
              ))}
            </ul>
          </Line>
        ) : null}
        {basis && isNews(basis, `${said} ${rule}`) ? <Line name="Based on">{sentence(basis)}</Line> : null}
        {f.savings.method ? <Line name="Saving">{sentence(readable(f.savings.method))}</Line> : null}
        <Line name="Check">
          {detectorNames[f.detector] ?? 'Extension'} <span className="mono muted">{f.detector}</span>
          {rule ? <p className="muted">{sentence(rule)}</p> : null}
        </Line>
      </dl>
    </div>
  )
}
