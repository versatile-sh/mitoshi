import type { CSSProperties, ReactNode } from 'react'
import { href } from '../../app/route'
import { dateTime, duration, relative } from '../../lib/format'
import { safeHref } from '../../lib/safeHref'
import { Avatar, Badge, RouteLink, Skeleton, Tip } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { issueState, reviewLook } from './context'
import type { PrContext, PrDetail, PrLabel } from './types'

const count = new Intl.NumberFormat('en-US')

const BLOCKS = 5

/** The five blocks of a diff stat: added blocks first, then removed, rounded so a side with any change keeps one block. */
export const diffBlocks = (additions: number, deletions: number): ('add' | 'del' | 'none')[] => {
  const total = additions + deletions
  if (total === 0) return Array.from({ length: BLOCKS }, () => 'none')
  let add = Math.round((additions / total) * BLOCKS)
  if (additions > 0 && add === 0) add = 1
  if (deletions > 0 && add === BLOCKS) add = BLOCKS - 1
  return Array.from({ length: BLOCKS }, (_, i) => (i < add ? 'add' : 'del'))
}

const Fact = ({ title, children }: { title: string; children: ReactNode }) => (
  <section className="pr-fact" aria-label={title}>
    <h3 className="pr-fact-title">{title}</h3>
    <div className="pr-fact-body">{children}</div>
  </section>
)

const Line = ({ k, children }: { k: string; children: ReactNode }) => (
  <div className="pr-fact-line">
    <span className="pr-fact-key">{k}</span>
    <span className="pr-fact-value">{children}</span>
  </div>
)

const dot = (color: string): CSSProperties => ({ ['--label-color' as string]: `#${color}` })

const Label = ({ label }: { label: PrLabel }) => (
  <span className="pr-label">
    {label.color ? <span className="pr-label-dot" style={dot(label.color)} aria-hidden /> : null}
    {label.name}
  </span>
)

const Pending = () => <Skeleton lines={1} />

/** The facts of a pull request beside its workflows: labels, size, timing, reviewers and the issues it closes. */
export const PrFacts = ({
  detail,
  context,
  greenIn,
  silent = false,
  now,
}: {
  detail: PrDetail
  context: PrContext | undefined
  greenIn: number | null
  /** No workflow ran on the latest commit, so the checks that passed there do not make it green. */
  silent?: boolean
  now: number
}) => {
  const { pr } = detail
  const known = context?.available === true ? context : undefined
  const loading = context === undefined
  const missing = <span className="muted">Not reported</span>
  const add = known?.additions ?? 0
  const del = known?.deletions ?? 0
  const files = known?.changed_files
  const filesTo = href({ name: 'pr', repo: pr.repo, number: pr.number, tab: 'files' })
  return (
    <div className="pr-facts">
      <Fact title="Labels">
        {loading ? (
          <Pending />
        ) : known && (known.labels ?? []).length > 0 ? (
          <span className="pr-labels">
            {(known.labels ?? []).map((l) => (
              <Label key={l.name} label={l} />
            ))}
          </span>
        ) : (
          <span className="muted">{known ? 'None' : 'Not reported'}</span>
        )}
      </Fact>
      <Fact title="Changes">
        {loading ? (
          <Pending />
        ) : known ? (
          <>
            <Line k="Commits">{known.commits === undefined ? '–' : count.format(known.commits)}</Line>
            <Line k="Files">
              <RouteLink className="pr-fact-link" to={filesTo}>
                {files === undefined ? 'Files changed' : `${count.format(files)} changed`}
              </RouteLink>
            </Line>
            <Line k="Lines">
              <span className="pr-diffstat">
                <span className="file-add mono">+{count.format(add)}</span>
                <span className="file-del mono">−{count.format(del)}</span>
                <span className="pr-diffstat-blocks" role="img" aria-label={`${add} added, ${del} removed`}>
                  {diffBlocks(add, del).map((b, i) => (
                    <span key={i} className={`pr-diffstat-block is-${b}`} />
                  ))}
                </span>
              </span>
            </Line>
          </>
        ) : (
          missing
        )}
      </Fact>
      <Fact title="Timing">
        <Line k="Opened">
          {loading ? (
            <Pending />
          ) : known?.created_at ? (
            <Tip tip={dateTime(Date.parse(known.created_at))}>
              <span>{relative(known.created_at, now)}</span>
            </Tip>
          ) : (
            '–'
          )}
        </Line>
        <Line k="Open to green">
          {greenIn !== null ? (
            <Tip tip="From opening the pull request to every check on its latest commit passing">
              <span className="mono">{duration(greenIn)}</span>
            </Tip>
          ) : (
            <span className="muted">
              {pr.state === 'open' && (silent || pr.checks.state !== 'success') ? 'Not green yet' : '–'}
            </span>
          )}
        </Line>
        <Line k="Updated">{relative(pr.updated_at, now)}</Line>
      </Fact>
      <Fact title="Reviewers">
        {loading ? (
          <Pending />
        ) : known ? (
          known.reviews.length === 0 ? (
            <span className="muted">No reviews yet</span>
          ) : (
            <ul className="pr-people">
              {known.reviews.map((r) => {
                const look = reviewLook(r.state)
                return (
                  <li key={r.author} className="pr-person">
                    <Avatar name={r.author} size="sm" />
                    <ClipText className="pr-person-name" tabbable={false}>
                      {r.author}
                    </ClipText>
                    <Badge tone={look.tone}>{look.label}</Badge>
                  </li>
                )
              })}
            </ul>
          )
        ) : (
          missing
        )}
      </Fact>
      <Fact title="Closes">
        {loading ? (
          <Pending />
        ) : known ? (
          known.closing.length === 0 ? (
            <span className="muted">No linked issues</span>
          ) : (
            <ul className="pr-people">
              {known.closing.map((i) => {
                const link = safeHref(i.url)
                const text = `#${i.number} ${i.title}`
                return (
                  <li key={i.number} className="pr-person">
                    {link ? (
                      <a className="pr-issue row-link" href={link} target="_blank" rel="noreferrer noopener">
                        <ClipText tabbable={false}>{text}</ClipText>
                      </a>
                    ) : (
                      <ClipText className="pr-issue">{text}</ClipText>
                    )}
                    <Badge tone={i.state === 'OPEN' ? 'ok' : 'neutral'}>{issueState(i.state)}</Badge>
                  </li>
                )
              })}
            </ul>
          )
        ) : (
          missing
        )}
      </Fact>
    </div>
  )
}
