import { Provider } from 'react-redux'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { logsApi } from './api'
import { lineAt } from './around'
import { LineBody } from './LineBody'
import type { LinesAround, LogLine } from './types'

const line: LogLine = {
  t: '2026-12-18T10:00:00Z',
  repo: 'o/r',
  workflow: 'ci',
  run_id: 7,
  attempt: 1,
  job: 'test-shard-2',
  job_id: 9,
  step: 'Run tests',
  level: 'error',
  text: '##[error]Process completed with exit code 1.',
}

const drawn = async (l: LogLine, answer?: LinesAround, inRow = false): Promise<string> => {
  const store = createStore()
  const at = lineAt(l)
  if (at && answer) await store.dispatch(logsApi.util.upsertQueryData('linesAround', at, answer))
  return renderToStaticMarkup(
    <Provider store={store}>
      <LineBody line={l} inRow={inRow} />
    </Provider>,
  )
}

const around: LinesAround = {
  from: 88,
  to: 88,
  lines: [
    { n: 87, text: '    --- FAIL: TestCart' },
    { n: 88, text: line.text },
    { n: 89, text: 'Cleaning up' },
  ],
}

describe('LineBody', () => {
  it('marks the line among the ones around it and leads to it in the log of its job', async () => {
    const html = await drawn(line, around)
    expect(html.match(/<li/g)).toHaveLength(3)
    expect(html).toMatch(
      /<li class="is-own" aria-current="true"[^>]*><span class="lg-n">88<\/span><span class="lg-said">Process completed with exit code 1\.<\/span><\/li>/,
    )
    expect(html).toMatch(/href="[^"]*job=9[^"]*line=88/)
  })

  it('says of each line where it stands, for a right click on it', async () => {
    const html = await drawn(line, around)
    for (const n of [87, 88, 89])
      expect(html).toMatch(new RegExp(`data-context="[^"]*job=9[^"]*line=${n}[^"]*"`))
    expect(html).toContain('data-context-text="Cleaning up"')
  })

  it('shows the line at once and keeps the room of the ones on their way', async () => {
    const html = await drawn(line)
    expect(html.match(/<li/g)).toHaveLength(1)
    expect(html).toContain('is-waiting')
    expect(html).not.toContain('line=')
  })

  it('waits for nothing where the job of the line is not known', async () => {
    const { job_id: _, ...rest } = line
    expect(await drawn(rest)).not.toContain('is-waiting')
  })

  it('can be scrolled to the side by the keyboard in a row, where nothing wraps', async () => {
    expect(await drawn(line, around, true)).toContain('tabindex="0"')
    expect(await drawn(line, around)).not.toContain('tabindex="0"')
  })
})
