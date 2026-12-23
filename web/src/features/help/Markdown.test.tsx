import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { Markdown } from './Markdown'
import { parseMarkdown } from './markdown'

const drawn = (text: string): string =>
  renderToStaticMarkup(
    <Markdown slug="03-the-portal" blocks={parseMarkdown(text)} onGuide={() => undefined} />,
  )

const PROJECT = 'https://github.com/versatile-sh/mitoshi/blob/main/docs/guide'

describe('a link of a guide', () => {
  it('has the address of its guide in the project, for a click that opens another tab', () => {
    expect(drawn('[Alerting](21-alerting.md#sinks)')).toContain(`href="${PROJECT}/21-alerting.md#sinks"`)
  })

  it('leads to a chapter of the same guide', () => {
    expect(drawn('[Queue](#queue)')).toContain(`href="${PROJECT}/03-the-portal.md#queue"`)
  })

  it('opens another tab only for a page outside of the guides', () => {
    expect(drawn('[Queue](#queue)')).not.toContain('target=')
    expect(drawn('[GitHub](https://github.com)')).toContain('target="_blank"')
  })
})

describe('a table of a guide', () => {
  it('names the column of each cell after the first when it has more than two', () => {
    const table = drawn('| Right | For | Without it |\n|---|---|---|\n| Checks | The checks | No checks |')
    expect(table).toContain('<td>Checks</td>')
    expect(table).toContain('<td data-label="For">The checks</td>')
    expect(table).toContain('<td data-label="Without it">No checks</td>')
  })

  it('is a small text for each row when it has more than three', () => {
    const wide = '| A | B | C | D |\n|---|---|---|---|\n| 1 | 2 | 3 | 4 |'
    expect(drawn(wide)).toContain('class="dt md-cards"')
    expect(drawn('| A | B | C |\n|---|---|---|\n| 1 | 2 | 3 |')).not.toContain('md-cards')
  })

  it('names none when it has two, or for an empty cell', () => {
    expect(drawn('| Key | |\n|---|---|\n| `Esc` | Close |')).not.toContain('data-label')
    expect(drawn('| A | B | C |\n|---|---|---|\n| 1 | | 3 |')).not.toContain('data-label="B"')
  })
})
