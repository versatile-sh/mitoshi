import { CopyButton, Icon, Note } from '../../ui'
import { samplerPrompt } from '../prs/samplerPrompt'
import { SAMPLER_DOCS } from './RunStats'
import './notMeasured.css'

export type NotMeasuredProps = { repo: string; what: readonly string[]; where: string }

const and = new Intl.ListFormat('en-GB', { type: 'conjunction' })

/** One line in the place of figures that nobody measured: which ones, and how to have them next time. `where` ends its first sentence, as in "this run". */
export const NotMeasured = ({ repo, what, where }: NotMeasuredProps) => (
  <div className="not-measured">
    <Note
      icon="info"
      action={
        <CopyButton
          text={() => samplerPrompt(repo, what)}
          subject="the two steps as a task for AI"
          label="Copy for AI"
        />
      }
    >
      {and.format(what)} {what.length === 1 ? 'was' : 'were'} not measured in {where}. To see{' '}
      {what.length === 1 ? 'it' : 'them'} next time,{' '}
      <a href={SAMPLER_DOCS} target="_blank" rel="noreferrer noopener">
        add two steps to the workflow <Icon name="external" size={12} />
      </a>
    </Note>
  </div>
)
