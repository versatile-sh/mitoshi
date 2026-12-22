import { useState } from 'react'
import { useConfig } from '../../app/config'
import { poll } from '../../api/api'
import { useNow } from '../../lib/now'
import { toProblem } from '../../lib/problem'
import {
  Badge,
  Banner,
  Button,
  Cell,
  CodeBlock,
  Empty,
  ErrorState,
  RelativeTime,
  SelectField,
  Skeleton,
  Switch,
} from '../../ui'
import { sessionOf } from '../../shell/session'
import { useExtensionsQuery, useReloadExtensionsMutation, useSwitchExtensionMutation } from './api'
import { addsText, deedText, didText, kindLabel, shortDigest, stateLook } from './read'
import type { ExtensionInfo, ExtensionsDoc } from './types'
import './extensions.css'

const LOOK_MS = 5000

const place = (p: ExtensionInfo['problems'][number]): string =>
  p.file ? `${p.file}${p.line ? `:${p.line}` : ''}` : ''

const Problems = ({ x }: { x: ExtensionInfo }) =>
  x.problems.length > 0 ? (
    <ul className="xt-problems" aria-label={`What is wrong with ${x.name}`}>
      {x.problems.map((p) => (
        <li key={`${place(p)}-${p.message}`}>
          {place(p) ? <span className="mono">{place(p)}</span> : null} {p.message}
        </li>
      ))}
      {x.running ? (
        <li className="muted">
          The last good version{x.running.version ? ` (${x.running.version})` : ''} stays in force until this
          is fixed.
        </li>
      ) : null}
    </ul>
  ) : null

const Did = ({ x, now }: { x: ExtensionInfo; now: number }) => {
  const recent = x.did.recent ?? []
  return (
    <div className="xt-did">
      <p className="xt-line">
        {didText(x)}
        {x.did.ms > 0 ? <span className="muted">, {x.did.ms} ms in all</span> : null}
      </p>
      {recent.length > 0 ? (
        <details>
          <summary>What it did lately</summary>
          <ul className="xt-deeds">
            {recent.slice(0, 10).map((d) => (
              <li key={`${d.at}-${d.part}-${d.run_id ?? 0}`}>
                <RelativeTime at={d.at} now={now} /> <span className="mono">{d.part}</span>{' '}
                <span className={d.error ? 'tone-danger' : undefined}>{deedText(d)}</span>
                {d.repo ? <span className="muted"> {d.repo}</span> : null}
              </li>
            ))}
          </ul>
        </details>
      ) : null}
    </div>
  )
}

const Row = ({
  x,
  now,
  busy,
  onSwitch,
}: {
  x: ExtensionInfo
  now: number
  busy: boolean
  onSwitch: ((on: boolean) => void) | null
}) => {
  const look = stateLook[x.state]
  return (
    <li className="xt-row">
      <div className="xt-head">
        <span className="xt-name mono">{x.name}</span>
        {x.version ? <span className="muted mono">{x.version}</span> : null}
        <Badge tone={look.tone}>{look.text}</Badge>
        {x.programs ? <Badge tone="neutral">runs a program</Badge> : null}
        <span className="xt-switch">
          {onSwitch ? (
            <Switch
              label={`${x.name} on`}
              hideLabel
              checked={x.state !== 'off'}
              onChange={(on) => !busy && onSwitch(on)}
            />
          ) : null}
        </span>
      </div>
      {x.description ? <p className="xt-line">{x.description}</p> : null}
      <p className="xt-line muted">
        {[addsText(x) ? `Adds ${addsText(x)}` : '', x.digest ? `digest ${shortDigest(x.digest)}` : '']
          .filter(Boolean)
          .join(' · ')}
        {x.loaded_at ? (
          <>
            {' · read '}
            <RelativeTime at={x.loaded_at} now={now} />
          </>
        ) : null}
      </p>
      <Problems x={x} />
      <Did x={x} now={now} />
    </li>
  )
}

const Write = ({ doc }: { doc: ExtensionsDoc }) => {
  const options = doc.templates.map((t) => ({
    value: `${t.kind}${t.program ? '-program' : ''}`,
    label: `${kindLabel[t.kind].label}${t.program ? ', a program' : ''}`,
  }))
  const [picked, setPicked] = useState(options[0]?.value ?? '')
  const at = options.findIndex((o) => o.value === picked)
  const template = doc.templates[at < 0 ? 0 : at]
  if (!template) return null
  const flags = template.program ? ' --program' : ''
  return (
    <Cell
      title="Write one"
      size="grow"
      info="An extension is a folder with a file extension.yaml. It is in force a few seconds after it is saved, and gone when the folder goes."
    >
      <div className="xt-write">
        <SelectField label="What it adds" value={picked} options={options} onChange={setPicked} />
        <p className="xt-line muted">{kindLabel[template.kind].adds}</p>
        <CodeBlock
          code={`mitoshi extension new ${template.kind} my-${template.kind}${flags}`}
          label="the command that writes this folder"
        />
        {template.files.map((f) => (
          <div key={f.name} className="xt-file">
            <p className="xt-line">
              <span className="mono">{f.name}</span>
              {f.exec ? <span className="muted"> has to be executable</span> : null}
            </p>
            <CodeBlock code={f.text} label={f.name} />
          </div>
        ))}
      </div>
    </Cell>
  )
}

const Notices = ({ doc }: { doc: ExtensionsDoc }) => (
  <>
    {doc.problem ? <Banner tone="danger">{doc.problem}</Banner> : null}
    {doc.programs ? null : (
      <Banner tone="info" icon="info">
        Extensions that run a program are off on this server. Its operator allows them with{' '}
        <code>extensions.programs: true</code>.
      </Banner>
    )}
    {doc.pinned_only ? (
      <Banner tone="info" icon="info">
        Only an extension whose digest is pinned in the configuration is read.
      </Banner>
    ) : null}
  </>
)

/** The extensions of this server: what each one adds, its state and last problem with its place, what it did lately, a switch, and a template to write a new one. */
export const ExtensionsTab = () => {
  const now = useNow(30_000)
  const session = sessionOf(useConfig())
  const admin = session.isAdmin || session.mode === 'local'
  const { data, isError, error, refetch } = useExtensionsQuery(undefined, poll(LOOK_MS))
  const [reload, reloading] = useReloadExtensionsMutation()
  const [change, changing] = useSwitchExtensionMutation()
  if (isError && !data)
    return (
      <Cell title="Extensions" size="grow" body="list">
        <ErrorState error={error} onRetry={() => void refetch()} />
      </Cell>
    )
  if (!data)
    return (
      <Cell title="Extensions" size="grow" body="list">
        <Skeleton lines={8} />
      </Cell>
    )
  const failed = changing.error ?? reloading.error
  return (
    <div className="xt-cols fill-grid">
      <Cell
        id="extensions"
        title="Installed"
        size="grow"
        stale={isError}
        data={data.extensions}
        meta={`${data.extensions.length} in ${data.dir}`}
        info={
          data.kept
            ? 'A switch is kept when the server starts again.'
            : 'A switch lasts until the server starts again, because this server has no store on disk.'
        }
        actions={
          admin && data.enabled ? (
            <Button
              variant="secondary"
              icon="refresh"
              disabled={reloading.isLoading}
              onClick={() => void reload()}
            >
              {reloading.isLoading ? 'Reading' : 'Read again'}
            </Button>
          ) : null
        }
      >
        <Notices doc={data} />
        {failed ? <Banner tone="danger">{toProblem(failed).detail || toProblem(failed).title}</Banner> : null}
        {!data.enabled ? (
          <Empty title="Extensions are off">
            Set <code>extensions.enabled: true</code> in the configuration of this server.
          </Empty>
        ) : data.extensions.length === 0 ? (
          <Empty title="No extension installed">
            Put a folder with a file <code>extension.yaml</code> in <code>{data.dir}</code>. It shows here a
            few seconds later, with no restart.
          </Empty>
        ) : (
          <ul className="xt-list">
            {data.extensions.map((x) => (
              <Row
                key={x.name}
                x={x}
                now={now}
                busy={changing.isLoading}
                onSwitch={admin ? (enabled) => void change({ name: x.name, enabled }) : null}
              />
            ))}
          </ul>
        )}
      </Cell>
      <Write doc={data} />
    </div>
  )
}
