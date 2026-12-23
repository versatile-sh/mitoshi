import { useAppDispatch } from '../../app/hooks'
import { runHref } from '../../app/route'
import { useNow } from '../../lib/now'
import { toProblem, wordsOf } from '../../lib/problem'
import { Badge, CopyButton, Note, RelativeTime, RouteLink, Switch } from '../../ui'
import { refreshAlerting } from '../alerting/api'
import { openHref } from '../alerting/openAt'
import { useRawConfigQuery } from '../settings/api'
import { inTurn } from '../settings/inTurn'
import { OpenRow } from '../settings/OpenRow'
import { Fact } from '../settings/Setting'
import { useLocked } from '../settings/Sheet'
import { useSwitches } from '../settings/switches'
import { useSwitchExtensionMutation } from './api'
import {
  addsText,
  deedText,
  didText,
  extensionAt,
  kindLabel,
  partAbout,
  partName,
  placeText,
  shortDigest,
  stateLook,
} from './words'
import type { ExtensionInfo, ExtensionPart } from './types'

const SHOWN_DEEDS = 10

const placeOfPart = (x: ExtensionInfo, part: ExtensionPart): string | undefined => {
  if (x.state !== 'ok') return undefined
  if (part.kind === 'sink') return openHref('sinks', `${x.name}:${part.id}`)
  return part.kind === 'detector' ? openHref('rules', `${x.name}:${part.id}`) : undefined
}

const Part = ({ x, part }: { x: ExtensionInfo; part: ExtensionPart }) => {
  const to = placeOfPart(x, part)
  const about = partAbout(part)
  return (
    <li className="xt-part">
      <span className="muted">{kindLabel[part.kind].label}</span>
      {to ? (
        <RouteLink className="goes" to={to}>
          {partName(part)}
        </RouteLink>
      ) : (
        <span>{partName(part)}</span>
      )}
      {about ? <span className="muted">{about}</span> : null}
      {part.program ? <Badge tone="neutral">Runs a program</Badge> : null}
    </li>
  )
}

const Problems = ({ x }: { x: ExtensionInfo }) =>
  x.problems.length > 0 ? (
    <Fact label="What is wrong">
      <ul className="st-lines">
        {x.problems.map((p) => (
          <li key={`${placeText(p)}-${p.message}`}>
            <Note icon="alert" tone={x.state === 'broken' ? 'danger' : 'warn'}>
              {p.message}
              {placeText(p) ? (
                <>
                  , at <span className="mono">{placeText(p)}</span>
                </>
              ) : null}
            </Note>
          </li>
        ))}
      </ul>
      {x.running ? (
        <p className="st-fact-note">
          The last good version{x.running.version ? ` (${x.running.version})` : ''} works on until this is
          repaired.
        </p>
      ) : null}
    </Fact>
  ) : null

const Deeds = ({ x, now }: { x: ExtensionInfo; now: number }) => {
  const recent = (x.did.recent ?? []).slice(0, SHOWN_DEEDS)
  return (
    <Fact label="What it did" help="Since this server started.">
      {didText(x)}
      {x.did.ms > 0 ? `, ${x.did.ms} ms in all` : ''}
      {recent.length > 0 ? (
        <ul className="st-lines xt-deeds">
          {recent.map((d) => (
            <li key={`${d.at}-${d.part}-${d.run_id ?? 0}`}>
              <span className={d.error ? 'st-bad' : undefined}>{deedText(d)}</span>
              {d.repo && d.run_id ? (
                <>
                  {' '}
                  in{' '}
                  <RouteLink className="row-link" to={runHref({ repo: d.repo, id: d.run_id, attempt: 1 })}>
                    a run of {d.repo}
                  </RouteLink>
                </>
              ) : null}
              , <RelativeTime at={d.at} now={now} />
            </li>
          ))}
        </ul>
      ) : null}
    </Fact>
  )
}

const State = ({ x, on, refused }: { x: ExtensionInfo; on: boolean; refused: string }) => {
  const isTurning = on !== (x.state !== 'off')
  const look = isTurning ? stateLook[on ? 'ok' : 'off'] : stateLook[x.state]
  const adds = addsText(x)
  if (refused)
    return (
      <span className="field-error" role="alert">
        {refused}
      </span>
    )
  if (!look) return adds ? `Adds ${adds}` : 'Adds nothing yet'
  return (
    <>
      <Badge tone={look.tone}>{look.text}</Badge>
      <span>{on ? x.problems[0]?.message : adds ? `Would add ${adds}` : ''}</span>
    </>
  )
}

export type ExtensionRowProps = { x: ExtensionInfo; open: boolean; onToggle: () => void }

/** One extension: its switch and what it adds, and under it what is wrong, what it did and which copy of it is in force. */
export const ExtensionRow = ({ x, open, onToggle }: ExtensionRowProps) => {
  const now = useNow(30_000)
  const locked = useLocked()
  const [change] = useSwitchExtensionMutation()
  const dispatch = useAppDispatch()
  const { refetch: readPartsAgain } = useRawConfigQuery(undefined, { selectFromResult: () => ({}) })
  const switches = useSwitches(async (name, enabled) => {
    const { error } = await inTurn(async () => change({ name, enabled }))
    if (error) return wordsOf(toProblem(error))
    void refreshAlerting(dispatch)
    void readPartsAgain()
    return ''
  })
  const { on, refusal } = switches.at(x.name, x.state !== 'off')
  return (
    <OpenRow
      id={extensionAt(x.name)}
      label={x.name}
      {...(x.version ? { code: x.version } : {})}
      help={x.description}
      open={open}
      onToggle={onToggle}
      control={
        <Switch
          label={`${x.name} is on`}
          hideLabel
          checked={on}
          disabled={locked !== ''}
          onChange={(enabled) => switches.turn(x.name, enabled)}
        />
      }
      aside={<State x={x} on={on} refused={refusal} />}
    >
      <Problems x={x} />
      <Fact label="What it adds">
        {x.adds.length > 0 ? (
          <ul className="st-lines">
            {x.adds.map((part) => (
              <Part key={`${part.kind}-${part.id}`} x={x} part={part} />
            ))}
          </ul>
        ) : (
          'Nothing that this server understands.'
        )}
      </Fact>
      <Deeds x={x} now={now} />
      {x.digest ? (
        <Fact
          label="Copy in force"
          help="The digest names these exact files. Pin it to allow no other."
          note={
            x.loaded_at ? (
              <>
                Read <RelativeTime at={x.loaded_at} now={now} />
              </>
            ) : null
          }
        >
          <span className="st-copy">
            <span className="mono">{shortDigest(x.digest)}</span>
            <CopyButton text={x.digest} label={null} subject="the whole digest" />
          </span>
        </Fact>
      ) : null}
    </OpenRow>
  )
}
