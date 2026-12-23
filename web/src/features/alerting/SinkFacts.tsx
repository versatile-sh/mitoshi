import { Fragment, useState, type ReactNode } from 'react'
import { href } from '../../app/route'
import { CodeBlock, Note, RouteLink } from '../../ui'
import { OpenRow } from '../settings/OpenRow'
import { Fact } from '../settings/Setting'
import { Group } from '../settings/Sheet'
import { eventLabel, sinkBlurb, sinkLabel, sinkRepos } from './derive'
import type { AlertSink } from './types'

const About = ({ s }: { s: AlertSink }) => {
  const { shown, more } = sinkRepos(s)
  if (shown.length === 0 && more === 0) return 'Every repository of this server'
  return (
    <>
      {shown.map((repo, i) => (
        <Fragment key={repo}>
          {i === 0 ? '' : i === shown.length - 1 && more === 0 ? ' and ' : ', '}
          <span className="mono">{repo}</span>
        </Fragment>
      ))}
      {more > 0 ? `${shown.length > 0 ? ' and ' : ''}${more} more` : ''}
    </>
  )
}

const sentence = (text: string): string => text.charAt(0).toUpperCase() + text.slice(1)

/** Why a sink sends nothing at all, for the one that cannot; nothing for one that works. */
export const Trouble = ({ s }: { s: AlertSink }): ReactNode => {
  if (s.enabled && !s.problem) return null
  return (
    <Fact label="State">
      <Note icon="alert" tone="warn">
        Nothing is delivered:{' '}
        {s.problem ?? (
          <>
            variable <span className="mono">{s.url_env}</span> is not set
          </>
        )}
        .
      </Note>
    </Fact>
  )
}

const kept = (s: AlertSink): string => {
  const at = s.url ?? s.routing_key ?? s.token
  if (at?.env) return `Read from ${at.env}`
  if (at?.kept) return 'Kept on this server'
  return at?.file ? `Read from ${at.file}` : ''
}

export type SinkFactsProps = {
  s: AlertSink
  /** The row with its last message or its test. */
  test: ReactNode
}

/** A sink in words, for a person who cannot change it or for one that an extension brings. */
export const SinkFacts = ({ s, test }: SinkFactsProps) => (
  <>
    <Group title="Where it sends">
      <Trouble s={s} />
      <Fact label="Kind" help={sinkBlurb[s.kind]}>
        {s.extension ? (
          <>
            From the extension{' '}
            <RouteLink className="goes mono" to={href({ name: 'settings', tab: 'extensions' })}>
              {s.extension}
            </RouteLink>
          </>
        ) : (
          sinkLabel[s.kind]
        )}
      </Fact>
      <Fact label="Address" help="Only the host is shown." note={kept(s)}>
        {s.target ? <span className="mono">{s.target}</span> : 'Not known yet'}
      </Fact>
      {test}
    </Group>
    <Group title="When it sends">
      <Fact label="Events">
        <ul className="st-lines">
          {s.on.map((e) => (
            <li key={e}>{sentence(eventLabel(e))}</li>
          ))}
        </ul>
      </Fact>
      <Fact label="Repositories">
        <About s={s} />
      </Fact>
    </Group>
  </>
)

/** The lines of the configuration file that say the same as the panel, closed until somebody asks. */
export const AsYaml = ({ code, label }: { code: string; label: string }) => {
  const [open, setOpen] = useState(false)
  return (
    <OpenRow
      id="alerting-yaml"
      label="As YAML"
      help="The same in mitoshi.yaml."
      open={open}
      onToggle={() => setOpen((v) => !v)}
    >
      <div className="al-file">
        <CodeBlock code={code} label={label} />
      </div>
    </OpenRow>
  )
}
