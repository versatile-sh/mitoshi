import { useState } from 'react'
import { useConfig } from '../../app/config'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { plural } from '../../lib/format'
import { useNow } from '../../lib/now'
import { toProblem, wordsOf } from '../../lib/problem'
import type { AppConfig } from '../../model/types'
import { Badge, Button, CopyButton, RelativeTime, RouteLink } from '../../ui'
import { useGithubActionsQuery } from '../actions/api'
import { useClearServerCacheMutation, useRawConfigQuery } from './api'
import { forgetAnswers, keptAnswers } from './browserCache'
import { draftStore } from './drafts'
import { parseNumber, type SettingsDoc, type SettingsPatch } from './model'
import { readFeatures, readPanelRows } from './read'
import { SaveBar } from './SaveBar'
import { settingHref } from './settingIndex'
import { Fact, NumberBox, Setting, Standing } from './Setting'
import { Group, Sheet } from './Sheet'
import { useSave, type Saver } from './useSave'

const MINUTE_MS = 60_000

type Draft = Partial<Record<'fast' | 'slow' | 'history', string | undefined>>

const drafts = draftStore<Draft>({})

type NumberField = {
  key: keyof Draft
  path: string
  flag: string
  label: string
  help: string
  unit: string
  value: number
  standard?: number
  min: number
  max: number
}

const fieldsOf = ({ general }: SettingsDoc): NumberField[] => [
  {
    key: 'fast',
    path: 'general.polling.fast_s',
    flag: 'polling.fast_s',
    label: 'Check while a run is going',
    help: 'How often the server asks GitHub about a repository with a run in progress.',
    unit: 'seconds',
    value: general.polling.fastS,
    min: 1,
    max: general.polling.maxS,
  },
  {
    key: 'slow',
    path: 'general.polling.slow_s',
    flag: 'polling.slow_s',
    label: 'Check while nothing runs',
    help: 'How often it asks about the others. A longer wait spends less of the GitHub limit.',
    unit: 'seconds',
    value: general.polling.slowS,
    min: 1,
    max: general.polling.maxS,
  },
  {
    key: 'history',
    path: 'general.history_runs',
    flag: 'history_runs',
    label: 'Earlier runs to compare with',
    help: 'How many runs of the same workflow say what is usual for it.',
    unit: 'runs',
    value: general.history.value,
    standard: general.history.default,
    min: general.history.min,
    max: general.history.max,
  },
]

/** What is wrong with the text of a number that has to be whole and inside its limits; empty when it is right. */
export const wholeNumberError = (text: string, min: number, max: number): string => {
  const v = parseNumber(text)
  if (v === null) return `Type a number from ${min} to ${max}.`
  if (!Number.isInteger(v)) return 'Only whole numbers.'
  return v < min || v > max ? `From ${min} to ${max}.` : ''
}

type Edited = { field: NumberField; text: string; changed: boolean; error: string }

const editedOf = (doc: SettingsDoc, draft: Draft): Edited[] =>
  fieldsOf(doc).map((field) => {
    const typed = draft[field.key]
    const text = typed ?? String(field.value)
    return {
      field,
      text,
      changed: parseNumber(text) !== field.value,
      error: typed === undefined ? '' : wholeNumberError(text, field.min, field.max),
    }
  })

const patchOf = (edited: Edited[]): SettingsPatch => {
  const changed = new Map(edited.filter((e) => e.changed).map((e) => [e.field.key, Number(e.text)]))
  const fast = changed.get('fast')
  const slow = changed.get('slow')
  const history = changed.get('history')
  return {
    general: {
      ...(fast === undefined && slow === undefined
        ? {}
        : {
            polling: {
              ...(fast === undefined ? {} : { fast_s: fast }),
              ...(slow === undefined ? {} : { slow_s: slow }),
            },
          }),
      ...(history === undefined ? {} : { history_runs: history }),
    },
  }
}

const Reading = ({ doc, edited, saver }: { doc: SettingsDoc; edited: Edited[]; saver: Saver }) => (
  <Group title="Reading GitHub">
    {edited.map(({ field: f, text, changed, error: typo }) => {
      const flag = doc.config.flags.find((x) => x.key === f.flag)?.flag
      const disabled = !doc.writable || flag !== undefined
      const set = (next: string | undefined) => {
        saver.touch(f.path)
        drafts.edit((d) => ({ ...d, [f.key]: next }))
      }
      const error = typo || saver.errors[f.path]
      return (
        <Setting
          key={f.key}
          id={f.key}
          label={f.label}
          help={f.help}
          htmlFor={`number-${f.key}`}
          {...(flag ? { off: `Set by ${flag} when the server started, so it cannot change here.` } : {})}
          aside={
            <Standing
              error={error}
              was={changed ? String(f.value) : undefined}
              facts={`${f.standard === undefined ? '' : `Default ${f.standard}. `}From ${f.min} to ${f.max}`}
              custom={f.standard !== undefined && f.value !== f.standard}
              disabled={disabled}
              onReset={() => set(changed || f.standard === undefined ? undefined : String(f.standard))}
            />
          }
        >
          <NumberBox
            id={`number-${f.key}`}
            value={text}
            unit={f.unit}
            invalid={Boolean(error)}
            disabled={disabled}
            onChange={set}
          />
        </Setting>
      )
    })}
  </Group>
)

const keep = (days: number): string => (days === -1 ? 'For ever' : plural(days, 'day'))

const Kept = ({ doc }: { doc: SettingsDoc }) => {
  const { store, retention } = doc.data
  const memory = store.kind === 'memory'
  const days: [string, number][] = retention
    ? [
        ['Runs', retention.runsDays],
        ['CPU and memory', retention.samplesDays],
        ['Logs', retention.logsDays],
        ['Audit log', retention.auditDays],
        ...(retention.e2eDays === 0 ? [] : [['Test results', retention.e2eDays] as [string, number]]),
      ]
    : []
  return (
    <Group title="What is kept">
      <Fact
        id="store"
        label="Store"
        help="Where runs, measurements and findings are."
        note={memory ? 'Everything is lost when the server stops.' : ''}
      >
        {memory ? 'In memory' : <span className="mono">{store.path || store.kind}</span>}
      </Fact>
      <Fact id="retention" label="How long" help="Set in the configuration file of the server.">
        {days.length === 0 ? (
          'As long as the store keeps it.'
        ) : (
          <dl className="st-pairs">
            {days.map(([name, n]) => (
              <div key={name}>
                <dt>{name}</dt>
                <dd>{keep(n)}</dd>
              </div>
            ))}
          </dl>
        )}
        {retention && !retention.enforced ? (
          <div className="st-fact-note">Nothing is deleted yet: the clean-up is switched off.</div>
        ) : null}
      </Fact>
    </Group>
  )
}

const Caches = ({ doc }: { doc: SettingsDoc }) => {
  const dispatch = useAppDispatch()
  const [clearServer, server] = useClearServerCacheMutation()
  const [said, setSaid] = useState('')
  const [forgot, setForgot] = useState(false)
  const here = useAppSelector(keptAnswers)
  const { caches } = doc.data
  const there = caches.reduce((n, c) => n + c.entries, 0)
  const clearLocal = () => {
    dispatch(forgetAnswers())
    setForgot(true)
  }
  const clearRemote = async () => {
    setSaid('')
    const res = await clearServer()
    if (!('error' in res)) setSaid('Cleared. The next page asks GitHub again.')
  }
  return (
    <Group title="Caches" note="Short copies that spare the GitHub limit.">
      <Setting
        id="caches"
        label="Answers kept by the server"
        help="Clear them when a page shows something older than GitHub."
        aside={
          server.error ? (
            <span className="field-error" role="alert">
              {wordsOf(toProblem(server.error))}
            </span>
          ) : (
            <span role="status">{said || `${plural(there, 'answer')} now`}</span>
          )
        }
      >
        <Button
          busy={server.isLoading}
          busyLabel="Clearing"
          disabled={!doc.writable}
          onClick={() => void clearRemote()}
        >
          Clear server caches
        </Button>
      </Setting>
      <Setting
        id="browser-cache"
        mine
        label="Answers kept by this browser"
        help="Every page reads its data again. Your settings stay."
        aside={<span role="status">{forgot ? 'Cleared' : `${plural(here, 'answer')} now`}</span>}
      >
        <Button onClick={clearLocal}>Clear browser cache</Button>
      </Setting>
      {caches.length === 0 ? null : (
        <Fact label="In the server now" help="Each answer is asked again once its time is over.">
          <dl className="st-pairs">
            {caches.map((c) => (
              <div key={c.name}>
                <dt>{c.name}</dt>
                <dd>
                  {plural(c.entries, 'answer')}, {plural(c.ttlS, 'second')} each
                </dd>
              </div>
            ))}
          </dl>
        </Fact>
      )}
    </Group>
  )
}

const File = ({ doc }: { doc: SettingsDoc }) => {
  const now = useNow(MINUTE_MS)
  const c = doc.config
  const path = c.file || doc.file
  const wrong = c.errors.length > 0
  return (
    <Group
      title="Configuration file"
      note="A saved file applies at once. A file with a mistake changes nothing."
    >
      <Fact
        id="file"
        label="File"
        help={
          doc.fileExists || c.file
            ? 'What you save on these pages is written here.'
            : 'Written on the first save.'
        }
        note={
          c.loadedAt ? (
            <>
              Read <RelativeTime at={c.loadedAt} now={now} />
            </>
          ) : null
        }
      >
        {path ? (
          <span className="st-copy">
            <span className="mono">{path}</span>
            <CopyButton text={path} subject="path" label={null} />
          </span>
        ) : (
          'None. The server runs on its defaults.'
        )}
      </Fact>
      {wrong ? (
        <Fact
          label="Mistakes"
          help="The server keeps the last file that was right."
          note={c.failedAt ? <RelativeTime at={c.failedAt} now={now} /> : null}
        >
          <ul className="st-lines">
            {c.errors.map((e) => (
              <li key={`${e.line}-${e.message}`} className="st-bad">
                {e.line > 0 ? `Line ${e.line}: ` : ''}
                {e.message}
              </li>
            ))}
          </ul>
        </Fact>
      ) : null}
      {c.restart.length > 0 ? (
        <Fact
          label="Waits for a restart"
          help="These keys changed, and the server reads them only when it starts."
        >
          <ul className="st-lines">
            {c.restart.map((r) => (
              <li key={r.key}>
                <span className="mono">{r.key}</span>
              </li>
            ))}
          </ul>
        </Fact>
      ) : null}
      {c.flags.length > 0 ? (
        <Fact
          label="Set on the command line"
          help="A flag wins over the file until the server starts without it."
        >
          <ul className="st-lines">
            {c.flags.map((f) => (
              <li key={f.key}>
                <span className="mono">{f.key}</span> by <span className="mono">{f.flag}</span>
              </li>
            ))}
          </ul>
        </Fact>
      ) : null}
      <FromFile />
    </Group>
  )
}

const FromFile = () => {
  const { data } = useRawConfigQuery()
  const features = readFeatures(data) ?? []
  const panels = readPanelRows(data) ?? []
  return (
    <>
      <Fact id="features" label="Features" help="Set under features in the file.">
        {features.length === 0 ? (
          'The usual ones.'
        ) : (
          <ul className="st-marks">
            {features.map((f) => (
              <li key={f.name}>
                <Badge tone="neutral">
                  <span className="mono">{f.name}</span> {f.enabled ? 'on' : 'off'}
                </Badge>
              </li>
            ))}
          </ul>
        )}
      </Fact>
      <Fact id="panels" label="Panels of the home page" help="Set under dashboard.panels in the file.">
        {panels.length === 0 ? (
          'The usual ones.'
        ) : (
          <ul className="st-lines">
            {panels.map((p) => (
              <li key={p.id}>
                <span className="mono">{p.id}</span>{' '}
                <span className="muted">
                  {p.type}
                  {p.target ? `, ${p.target}` : ''}
                </span>
              </li>
            ))}
          </ul>
        )}
      </Fact>
    </>
  )
}

const modeText: Record<AppConfig['mode'], { name: string; start: string }> = {
  local: { name: 'Local, for the person who started it', start: 'Started with mitoshi serve.' },
  server: { name: 'Team, with accounts', start: 'Started with mitoshi server.' },
  demo: { name: 'Demo', start: 'Sample data. Nothing is saved.' },
}

const hostName = (): string => (typeof location === 'undefined' ? 'localhost' : location.hostname)

const thisMachine = (host: string): boolean =>
  host === 'localhost' || host === '[::1]' || host.startsWith('127.')

const NO_ACCOUNT = 'On your own machine there is no account and no password.'

/** What a local server asks of a browser: nothing, or one link the first time when it may act on GitHub or answers other machines. */
export const LocalSignIn = ({ byLink }: { byLink: boolean }) => (
  <Fact
    id="sign-in"
    label="Sign-in"
    help={NO_ACCOUNT}
    note={
      byLink
        ? 'Only a team server with a provider, such as GitHub or Okta, has a page to sign in.'
        : 'With actions switched on, each browser opens the link of mitoshi serve once and stays in for 30 days. Only a team server with a provider has a page to sign in.'
    }
  >
    {byLink ? (
      <>
        Once in each browser, with the link that <code>mitoshi serve</code> prints. It lasts 30 days.
      </>
    ) : (
      'None'
    )}
  </Fact>
)

const Local = () => {
  const repo = useConfig().repos[0] ?? ''
  const { data: actions } = useGithubActionsQuery({ repo }, { skip: repo === '' })
  return <LocalSignIn byLink={actions?.enabled === true || !thisMachine(hostName())} />
}

const SignIn = () => {
  const { mode } = useConfig()
  if (mode === 'local') return <Local />
  return (
    <Fact id="sign-in" label="Sign-in" help={NO_ACCOUNT}>
      {mode === 'demo' ? (
        'None'
      ) : (
        <>
          With an account.{' '}
          <RouteLink className="goes" to={settingHref({ tab: 'access', id: 'providers' })}>
            Ways to sign in
          </RouteLink>
        </>
      )}
    </Fact>
  )
}

const Running = () => {
  const c = useConfig()
  return (
    <Group title="This server">
      <Fact id="session" label="Mode" help={modeText[c.mode].start}>
        {modeText[c.mode].name}
      </Fact>
      <SignIn />
      {c.version ? (
        <Fact label="Version">
          <span className="mono">{c.version}</span>
        </Fact>
      ) : null}
      <Fact label="CPU and memory" help="What the sampler measures while a job runs.">
        {c.sampler ? 'Accepted' : 'Not accepted'}
      </Fact>
    </Group>
  )
}

/** How this server reads GitHub, what it keeps, its caches and its configuration file. */
export const ServerTab = ({ doc }: { doc: SettingsDoc }) => {
  const saver = useSave()
  const edited = editedOf(doc, drafts.use())
  const changes = edited.filter((f) => f.changed).length
  const wrong = edited.filter((e) => e.error !== '' || saver.errors[e.field.path]).length
  const save = async () => {
    if (changes === 0 || wrong > 0) return
    const done = drafts.send()
    if (await saver.save(patchOf(edited))) done()
  }
  return (
    <Sheet
      tab="data"
      locked={doc.writable ? '' : doc.readOnlyReason || 'This server is read only.'}
      onSave={() => void save()}
      foot={
        <SaveBar
          changes={changes}
          wrong={wrong}
          saving={saver.saving}
          saved={saver.notice}
          problem={saver.problem}
          onDiscard={() => {
            saver.touch(...Object.keys(saver.errors))
            drafts.clear()
          }}
        />
      }
    >
      <Reading doc={doc} edited={edited} saver={saver} />
      <Kept doc={doc} />
      <Caches doc={doc} />
      <File doc={doc} />
      <Running />
    </Sheet>
  )
}
