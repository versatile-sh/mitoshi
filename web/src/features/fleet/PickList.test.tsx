import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { PickList } from './PickList'

const items = [
  { key: 'a', title: 'First', mark: 'low', figures: '2 runs' },
  { key: 'b', title: 'Second', note: 'why it failed', mark: 'high', figures: '1 run' },
]

describe('PickList', () => {
  const html = renderToStaticMarkup(<PickList label="Causes" items={items} picked="b" />)

  it('opens each row by a link over the whole row, which keeps the choice in the address', () => {
    expect(html.match(/row-link/g)).toHaveLength(2)
    expect(html).toContain('href="#/?open=a"')
  })

  it('marks the open row only', () => {
    expect(html.match(/is-picked/g)).toHaveLength(1)
    expect(html).toMatch(/<li class="is-picked">.*Second/)
    expect(html.match(/aria-current/g)).toHaveLength(1)
  })
})
