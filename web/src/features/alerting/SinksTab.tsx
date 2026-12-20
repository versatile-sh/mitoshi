import { Badge, Cell } from '../../ui'
import { eventLabel, sinkBlurb, sinkGroups, sinkLabel } from './derive'
import { ConfigHint, Item, Section } from './Item'
import type { AlertingView, AlertSink } from './types'
import { GuidedEmpty } from '../onboarding/empty'

const example = `sinks:
  - { type: slack, url_env: SLACK_WEBHOOK_URL, on: [failure, "finding:high"] }`

const when = (s: AlertSink): string => `Sends when ${s.on.map(eventLabel).join(' or ')}.`

const where = (s: AlertSink) =>
  s.target ? (
    <>
      Posts to <span className="mono">{s.target}</span>
    </>
  ) : (
    <>
      Variable <span className="mono">{s.url_env}</span> is not set, so nothing is delivered.
    </>
  )

/** The notification sinks by kind, with the events each one sends and where it posts. */
export const SinksTab = ({ view }: { view: AlertingView }) => {
  const groups = sinkGroups(view.sinks)
  return (
    <Cell
      id="alerting-sinks"
      size="fill"
      title="Sinks"
      info="A sink delivers an event of a run, such as a failure or a high finding, to a webhook. The URL is read from an environment variable and never shown in full."
      meta={`${view.sinks.length} configured`}
      scroll
      data={view.sinks}
    >
      <ConfigHint file={view.config_file} />
      {groups.length === 0 ? (
        <GuidedEmpty
          title="No sink configured"
          why={
            <>
              Nothing is sent out of this server. Add a sink under <code>sinks:</code> to get a message when a
              run fails.
            </>
          }
          action={{ kind: 'command', code: example, label: 'sink example YAML' }}
        />
      ) : (
        <div className="al-sections">
          {groups.map((g) => (
            <Section key={g.kind} title={sinkLabel[g.kind]} count={g.sinks.length} blurb={sinkBlurb[g.kind]}>
              {g.sinks.map((s) => (
                <Item
                  key={s.id}
                  id={s.id}
                  title={sinkLabel[s.kind]}
                  summary={when(s)}
                  facts={where(s)}
                  state={
                    <Badge tone={s.enabled ? 'ok' : 'neutral'}>{s.enabled ? 'Active' : 'Disabled'}</Badge>
                  }
                  yaml={s.yaml}
                />
              ))}
            </Section>
          ))}
        </div>
      )}
    </Cell>
  )
}
