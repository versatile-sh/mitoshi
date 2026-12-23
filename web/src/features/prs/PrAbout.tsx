import type { CSSProperties, ReactNode } from 'react'
import { href } from '../../app/route'
import { dateTime, plural, relative } from '../../lib/format'
import { safeHref } from '../../lib/safeHref'
import { Avatar, Badge, Cell, LinkButton, Note, RouteLink, Skeleton, Tip } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { issueState, reviewLook } from './context'
import { canParseHtml, HtmlBody } from './HtmlBody'
import { PrBody } from './PrBody'
import type { PrContext, PrLabel, PrReview, PrSummary } from './types'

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

const Fact = ({ name, children }: { name: string; children: ReactNode }) => (
  <div className="pr-fact">
    <dt>{name}</dt>
    <dd>{children}</dd>
  </div>
)

const dot = (color: string): CSSProperties => ({ ['--label-color' as string]: `#${color}` })

const Label = ({ label }: { label: PrLabel }) => (
  <span className="pr-label">
    {label.color ? <span className="pr-label-dot" style={dot(label.color)} aria-hidden /> : null}
    {label.name}
  </span>
)

const Changes = ({ pr, context }: { pr: PrSummary; context: PrContext }) => {
  const { additions = 0, deletions = 0, changed_files: files, commits } = context
  return (
    <>
      {commits === undefined ? null : <span>{plural(commits, 'commit')}</span>}
      <RouteLink className="goes" to={href({ name: 'pr', repo: pr.repo, number: pr.number, tab: 'files' })}>
        {files === undefined ? 'Files changed' : `${count.format(files)} ${files === 1 ? 'file' : 'files'}`}
      </RouteLink>
      <span className="pr-diffstat">
        <span className="file-add mono">+{count.format(additions)}</span>
        <span className="file-del mono">−{count.format(deletions)}</span>
        <span
          className="pr-diffstat-blocks"
          role="img"
          aria-label={`${additions} added, ${deletions} removed`}
        >
          {diffBlocks(additions, deletions).map((b, i) => (
            <span key={i} className={`pr-diffstat-block is-${b}`} />
          ))}
        </span>
      </span>
    </>
  )
}

const Reviewer = ({ review }: { review: PrReview }) => {
  const look = reviewLook(review.state)
  return (
    <li className="pr-person">
      <Avatar name={review.author} size="sm" />
      <ClipText className="pr-person-name" tabbable={false}>
        {review.author}
      </ClipText>
      <Badge tone={look.tone}>{look.label}</Badge>
    </li>
  )
}

const Closed = ({ issue }: { issue: PrContext['closing'][number] }) => {
  const link = safeHref(issue.url)
  const text = `#${issue.number} ${issue.title}`
  return (
    <li className="pr-person">
      {link ? (
        <a className="pr-issue goes" href={link} target="_blank" rel="noreferrer noopener">
          <ClipText tabbable={false}>{text}</ClipText>
        </a>
      ) : (
        <ClipText className="pr-issue">{text}</ClipText>
      )}
      <Badge tone={issue.state === 'OPEN' ? 'ok' : 'neutral'}>{issueState(issue.state)}</Badge>
    </li>
  )
}

/** Whether the reviewers need a row of their own: one who decided is named beside the state of the review already. */
export const needsReviewers = (c: PrContext): boolean =>
  c.reviews.length > 1 || c.reviews.some((r) => r.state !== 'APPROVED' && r.state !== 'CHANGES_REQUESTED')

const Facts = ({ pr, context, now }: { pr: PrSummary; context: PrContext; now: number }) => {
  const labels = context.labels ?? []
  const updated = relative(pr.updated_at, now)
  const opened = context.created_at ? relative(context.created_at, now) : ''
  return (
    <dl className="pr-facts">
      {labels.length > 0 ? (
        <Fact name="Labels">
          {labels.map((l) => (
            <Label key={l.name} label={l} />
          ))}
        </Fact>
      ) : null}
      <Fact name="Changes">
        <Changes pr={pr} context={context} />
      </Fact>
      <Fact name="Opened">
        {context.created_at ? (
          <Tip tip={dateTime(Date.parse(context.created_at))}>
            <span>{opened}</span>
          </Tip>
        ) : null}
        {updated === opened ? null : (
          <Tip tip={dateTime(Date.parse(pr.updated_at))}>
            <span className="muted">{opened ? `updated ${updated}` : `Updated ${updated}`}</span>
          </Tip>
        )}
      </Fact>
      {needsReviewers(context) ? (
        <Fact name="Reviewers">
          <ul className="pr-people">
            {context.reviews.map((r) => (
              <Reviewer key={r.author} review={r} />
            ))}
          </ul>
        </Fact>
      ) : null}
      {context.closing.length > 0 ? (
        <Fact name="Closes">
          <ul className="pr-people">
            {context.closing.map((i) => (
              <Closed key={i.number} issue={i} />
            ))}
          </ul>
        </Fact>
      ) : null}
    </dl>
  )
}

const Description = ({ pr, context }: { pr: PrSummary; context: PrContext }) => {
  const onGitHub = safeHref(pr.url)
  if ((context.body ?? '') === '') return <p className="muted">No description provided.</p>
  return (
    <>
      {context.body_html && canParseHtml() ? (
        <HtmlBody html={context.body_html} />
      ) : (
        <PrBody text={context.body ?? ''} prUrl={pr.url} />
      )}
      {context.body_truncated && !context.body_html ? (
        <Note
          icon="alert"
          tone="warn"
          action={
            onGitHub ? (
              <LinkButton
                href={onGitHub}
                icon="external"
                external
                label="Read the whole description on GitHub"
              >
                On GitHub
              </LinkButton>
            ) : undefined
          }
        >
          The description is long and is cut here.
        </Note>
      ) : null}
    </>
  )
}

export type PrAboutProps = {
  pr: PrSummary
  context: PrContext | undefined
  room: boolean
  now: number
}

/** What a pull request is: its labels, its size, its age, the people and the issues it closes, and then its description. */
export const PrAbout = ({ pr, context, room, now }: PrAboutProps) => (
  <Cell
    id="pr-about"
    size={room ? 'fill' : 'grow'}
    title="Details"
    info="What GitHub knows about this pull request and the description its author wrote. Links in the description open on GitHub."
    data={context}
  >
    {context === undefined ? (
      <Skeleton lines={8} />
    ) : context.available ? (
      <div className="pr-about">
        <Facts pr={pr} context={context} now={now} />
        <section className="pr-described" aria-labelledby="pr-description">
          <h3 id="pr-description">Description</h3>
          <Description pr={pr} context={context} />
        </section>
      </div>
    ) : (
      <p className="muted">GitHub did not send the details of this pull request.</p>
    )}
  </Cell>
)
