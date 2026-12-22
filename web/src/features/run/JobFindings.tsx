import type { Finding } from '../../model/types'
import { Empty } from '../../ui'
import { FindingBody } from './FindingBody'
import { byImpact, findingTitle } from './insight'
import './findings.css'

export type JobFindingsProps = { findings: readonly Finding[]; repo: string; running: boolean }

/** What the checks found in one job, the worst first, each with what to do. */
export const JobFindings = ({ findings, repo, running }: JobFindingsProps) =>
  findings.length === 0 ? (
    <Empty title={running ? 'Nothing found so far' : 'Nothing to fix in this job'}>
      {running
        ? 'The checks run again each time a job ends.'
        : 'What concerns the whole run is on the Insights tab.'}
    </Empty>
  ) : (
    <ul className="job-findings">
      {findings.toSorted(byImpact).map((f) => (
        <li key={f.id}>
          <h3 className="job-finding-title">{findingTitle(f)}</h3>
          <FindingBody f={f} repo={repo} />
        </li>
      ))}
    </ul>
  )
