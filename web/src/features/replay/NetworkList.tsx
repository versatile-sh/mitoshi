import { useMemo, useState } from 'react'
import { bytes, count } from '../../lib/format'
import { ms } from '../e2e/derive'
import { Empty, Icon, KeyValueList, Note, Segmented, type KeyValueItem } from '../../ui'
import type { ListProps } from './ConsoleList'
import { More } from './More'
import { isBad } from './model'
import { Rows } from './Rows'
import { timingParts, type Request, type TimingPart } from './types'
import { homeOf, shortUrl } from './urls'
import { cutText, lackText } from './words'

type Shown = 'all' | 'failed'

const timingName: Record<TimingPart, string> = {
  dns: 'DNS',
  connect: 'Connect',
  tls: 'TLS',
  send: 'Send',
  wait: 'Wait',
  receive: 'Receive',
}

const statusOf = (r: Request): string => (r.failure ? 'Failed' : r.status > 0 ? String(r.status) : 'None')

const sizeOf = (n: number): string => (n < 0 ? 'not known' : bytes(n))

const factsOf = (r: Request): KeyValueItem[] => {
  const timed = timingParts.filter((p) => r.timing[p] >= 0)
  return [
    {
      key: 'Answer',
      value:
        r.failure ||
        (r.status > 0 ? `${r.status} ${r.status_text}`.trim() : 'No answer until the end of the test'),
    },
    { key: 'Kind', value: r.kind },
    { key: 'Began', value: `${ms(r.at_ms)}, took ${ms(r.duration_ms)}` },
    ...(timed.length > 0
      ? [{ key: 'Time', value: timed.map((p) => `${timingName[p]} ${ms(r.timing[p])}`).join(', ') }]
      : []),
    { key: 'Size', value: `${sizeOf(r.size_bytes)} received, ${sizeOf(r.sent_bytes)} sent` },
  ]
}

const share = (at: number, total: number): string =>
  `${Math.min(100, Math.max(0, (at / total) * 100)).toFixed(3)}%`

/** Every request of the page on one scale of time. One that is chosen moves the replay to its start and tells its times and sizes. */
export const NetworkList = ({ replay, now, total, onSeek }: ListProps & { total: number }) => {
  const { requests: all } = replay
  const [shown, setShown] = useState<Shown>('all')
  const [picked, setPicked] = useState<Request | null>(null)
  const failed = useMemo(() => all.filter(isBad), [all])
  const home = useMemo(() => homeOf(all), [all])
  const rows = shown === 'failed' ? failed : all
  if (all.length === 0)
    return (
      <Empty title={replay.missing.includes('requests') ? 'No network here' : 'No request'}>
        {replay.missing.includes('requests')
          ? lackText('requests', replay.tool)
          : 'The page asked for nothing during this test.'}
      </Empty>
    )
  const later = rows.findIndex((r) => r.at_ms > now)
  const present = later === -1 ? rows.length : later
  return (
    <div className="replay-list is-network" style={{ ['--now' as string]: share(now, total) }}>
      {failed.length > 0 && failed.length < all.length ? (
        <div className="replay-tools">
          <Segmented
            label="Requests"
            value={shown}
            options={[
              { value: 'all', label: `All ${count(all.length)}` },
              { value: 'failed', label: `Failed ${count(failed.length)}` },
            ]}
            onChange={setShown}
          />
        </div>
      ) : null}
      {replay.cut.includes('requests') ? <Note icon="info">{cutText('requests', all.length)}</Note> : null}
      <div className="replay-heads" aria-hidden>
        <span>Request</span>
        <span className="replay-num">Status</span>
        <span className="replay-num is-size">Size</span>
        <span className="replay-num">Time</span>
        <span className="replay-scale mono">
          <span>0</span>
          <span>{ms(total)}</span>
        </span>
      </div>
      <Rows
        label="Requests of the page"
        items={rows}
        picked={picked ? rows.indexOf(picked) : -1}
        seen={Math.max(0, present - 1)}
        rowClass={(r, i) => `replay-request${isBad(r) ? ' is-bad' : ''}${i >= present ? ' is-later' : ''}`}
        onPick={(i) => {
          const r = rows[i]
          if (!r) return
          setPicked(r)
          onSeek(r.at_ms)
        }}
      >
        {(r) => (
          <>
            <span className="replay-text mono">
              {r.method === 'GET' ? '' : `${r.method} `}
              {shortUrl(r.url, home)}
            </span>
            <span className="replay-num replay-status">
              {isBad(r) ? <Icon name="x" size={12} /> : null}
              {statusOf(r)}
            </span>
            <span className="replay-num is-size">{r.size_bytes < 0 ? '' : bytes(r.size_bytes)}</span>
            <span className="replay-num">{ms(r.duration_ms)}</span>
            <span className="replay-fall" aria-hidden>
              <span
                className="replay-fall-bar"
                style={{
                  insetInlineStart: `min(${share(r.at_ms, total)}, 100% - 2px)`,
                  inlineSize: share(Math.min(r.duration_ms, total - r.at_ms), total),
                }}
              />
            </span>
          </>
        )}
      </Rows>
      {picked ? (
        <More title={`${picked.method} request`} text={picked.url} onClose={() => setPicked(null)}>
          <p className="replay-more-text mono">{picked.url}</p>
          <KeyValueList items={factsOf(picked)} />
        </More>
      ) : null}
    </div>
  )
}
