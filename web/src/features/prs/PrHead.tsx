import { shortSha } from '../../lib/format'
import { commitWeb } from '../../lib/githubWeb'
import { Chip, HeadBar, HeadState, Icon } from '../../ui'
import type { PrSummary } from './types'
import type { Verdict } from './verdict'

/** Whether a pull request can merge, which branch goes where and whose it is, beside its name. */
export const PrHead = ({ pr, verdict }: { pr: PrSummary; verdict: Verdict }) => (
  <HeadBar
    title={`#${pr.number} ${pr.title}`}
    facts={
      <>
        <HeadState tone={verdict.tone} tip={verdict.reason}>
          {verdict.title}
        </HeadState>
        <Chip icon="branch">
          {pr.branch}
          <Icon className="pr-into" name="arrow-right" size={12} label="into" />
          {pr.base}
        </Chip>
        <a
          className="goes"
          href={commitWeb(pr, pr.head_sha)}
          target="_blank"
          rel="noreferrer"
          title="Open the latest commit on GitHub"
        >
          <Chip icon="commit">{shortSha(pr.head_sha)}</Chip>
        </a>
        <span className="run-fact" title={pr.author}>
          {pr.author}
        </span>
      </>
    }
  />
)
