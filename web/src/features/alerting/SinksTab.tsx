import { useState } from 'react'
import { poll } from '../../api/api'
import { useConfig } from '../../app/config'
import { href, replaceHash } from '../../app/route'
import { plural } from '../../lib/format'
import { useMedia } from '../../lib/media'
import { useNow } from '../../lib/now'
import { Badge, Cell, CodeBlock, Empty, Icon, Note, RelativeTime } from '../../ui'
import { SinkMark } from '../integrations/Brand'
import { STACKED } from '../run/Detail'
import { Fact } from '../settings/Setting'
import { Group } from '../settings/Sheet'
import { AddButton } from './AddButton'
import { useRecentAlertsQuery } from './api'
import { AsYaml } from './AsYaml'
import { sinkLine } from './derive'
import { ListRow } from './ListRow'
import { newHref, openHref, useOpenAt, useRowInView } from './openAt'
import { Side } from './Side'
import { SinkFacts } from './SinkFacts'
import { firstRow, SinkPanel, useNewKind, useUnsavedSinks } from './SinkPanel'
import { NOTHING_SENT, Said, SinkTest } from './SinkTest'
import type { AlertingView, AlertSink, Delivery } from './types'
import { useReason } from './useReason'

const TAB = 'sinks'

const ADD = 'alerting-new-sink'

const example = `sinks:
  - { type: slack, url_env: SLACK_WEBHOOK_URL, on: [failure, "finding:high"] }`

const slack = 'To hear of a run in Slack,'

const slackWay = {
  paste: `${slack} add an incoming webhook to a channel there, paste its address here and send a test message.`,
  variable: `${slack} put the address of an incoming webhook in a variable that starts with MITOSHI_SINK_ where the server runs, choose it here and send a test message.`,
  file: `${slack} put the address of an incoming webhook in a variable where the server runs and name that variable in mitoshi.yaml.`,
  ask: `${slack} ask an administrator of this server to add an incoming webhook of your channel here.`,
}

const Lately = ({ s, last, unsaved }: { s: AlertSink; last: Delivery | undefined; unsaved: boolean }) => {
  const now = useNow(60_000)
  if (unsaved) return <span className="st-pending">Not saved</span>
  if (!s.enabled) return <Badge tone="warn">Not ready</Badge>
  if (!last) return null
  const sent = last.outcome === 'sent'
  return (
    <span className="al-said">
      <Icon name={sent ? 'check' : 'x'} size={14} className={sent ? 'is-ok' : 'is-bad'} />
      <span>
        {sent ? 'Sent' : 'Failed'} <RelativeTime at={last.at} now={now} />
      </span>
    </span>
  )
}

type ReaderProps = {
  s: AlertSink
  last: Delivery | undefined
  /** Why this one cannot be changed here, when the page does not say it. */
  why: string
  may: boolean
  picked: boolean
  onClose: () => void
  onSent: () => void
}

const Reader = ({ s, last, why, may, picked, onClose, onSent }: ReaderProps) => (
  <Side title={s.id} picked={picked} onClose={onClose}>
    {why ? (
      <div className="al-why">
        <Note icon="info">{why}</Note>
      </div>
    ) : null}
    <SinkFacts
      s={s}
      test={
        may ? (
          <SinkTest s={s} last={last} onSent={onSent} />
        ) : (
          <Fact label="Last message">{last ? <Said d={last} /> : NOTHING_SENT}</Fact>
        )
      }
    />
    {s.yaml && !s.extension ? (
      <Group title="This sink">
        <AsYaml code={s.yaml} label={`${s.id} as YAML`} />
      </Group>
    ) : null}
  </Side>
)

/** Opens the form of a new sink; it stands at the end of the tabs. */
export const AddSink = ({ view }: { view: AlertingView }) => {
  const at = useOpenAt()
  const stacked = useMedia(STACKED)
  const kind = useNewKind()
  return (
    <AddButton
      id={ADD}
      label="New sink"
      to={newHref(TAB)}
      first={firstRow(kind)}
      open={at.fresh || (view.sinks.length === 0 && !stacked)}
      off={useReason(view, TAB)}
    />
  )
}

/** The sinks with what each one sends and what became of its last message; the open one is a form beside the list, with a message to try it. */
export const SinksTab = ({ view }: { view: AlertingView }) => {
  const seldom = useConfig().sync === 'on-demand'
  const at = useOpenAt()
  const stacked = useMedia(STACKED)
  const [saved, setSaved] = useState({ name: '', made: false })
  const { data: recent, refetch } = useRecentAlertsQuery(undefined, poll(10_000))
  const unsaved = useUnsavedSinks(view.sinks)
  const reason = useReason(view, TAB)
  const { sinks, edit } = view
  useRowInView(at.id)
  const editable = edit !== undefined && reason === ''
  const none = sinks.length === 0
  const picked = sinks.find((s) => s.id === at.id)
  const fresh = editable && (at.fresh || (none && !stacked))
  const open = fresh ? undefined : (picked ?? sinks[0])
  const hidden = open?.repos_hidden ?? 0
  const lastOf = (s: AlertSink) => recent?.deliveries.find((d) => d.sink === s.id)
  const close = () => replaceHash(href({ name: 'alerting', tab: TAB }))
  const closeToAdd = () => {
    close()
    document.getElementById(ADD)?.focus({ preventScroll: true })
  }
  const sent = () => {
    setSaved({ name: '', made: false })
    void refetch()
  }
  return (
    <>
      {reason || seldom ? (
        <div className="al-notes">
          {reason ? <Note icon="info">{reason}</Note> : null}
          {seldom ? (
            <Note icon="info">
              This server reads GitHub only when you ask: a sink hears only of the runs that somebody opens or
              follows. <code>mitoshi serve --sync background</code> reports every run.
            </Note>
          ) : null}
        </div>
      ) : null}
      <div className="panel-frame al-frame">
        <Cell
          id="alerting-sinks"
          size="fill"
          title="Where messages go"
          info="A sink sends what happens in a run to a chat, an on-call tool or an endpoint of your own."
          data={sinks}
        >
          {none ? (
            <div className="al-none">
              <Empty title="Nothing is sent yet">
                {slackWay[!edit ? 'ask' : !editable ? 'file' : edit.paste ? 'paste' : 'variable']}
              </Empty>
              {edit && !editable ? <CodeBlock code={example} label="a sink in YAML" /> : null}
            </div>
          ) : (
            <ul className="al-rows" aria-label="Sinks">
              {sinks.map((s) => (
                <ListRow
                  key={s.id}
                  to={openHref(TAB, s.id)}
                  open={s === (stacked ? picked : open)}
                  mark={<SinkMark kind={s.kind} />}
                  name={s.id}
                  sub={sinkLine(s)}
                  end={<Lately s={s} last={lastOf(s)} unsaved={unsaved.has(s.id)} />}
                />
              ))}
            </ul>
          )}
        </Cell>
        {editable && (fresh || (open && !open.extension && hidden === 0)) ? (
          <SinkPanel
            key={open?.id ?? 'new'}
            sink={open}
            edit={edit}
            taken={sinks.map((s) => s.id)}
            last={open && lastOf(open)}
            saved={saved.name !== open?.id ? undefined : saved.made ? 'made' : 'changed'}
            picked={at.fresh || picked !== undefined}
            asked={at.fresh}
            onClose={fresh ? closeToAdd : close}
            onSaved={(name) => {
              setSaved({ name, made: open === undefined })
              replaceHash(openHref(TAB, name))
            }}
            onRemoved={closeToAdd}
            onSent={sent}
          />
        ) : open ? (
          <Reader
            key={open.id}
            s={open}
            last={lastOf(open)}
            may={editable}
            why={
              editable && hidden > 0
                ? `It names ${plural(hidden, 'repository', 'repositories')} that you cannot see, so it is changed in the configuration file.`
                : ''
            }
            picked={picked !== undefined}
            onClose={close}
            onSent={sent}
          />
        ) : null}
      </div>
    </>
  )
}
