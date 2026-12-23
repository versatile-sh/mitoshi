import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { findInHelp, guideEntries, readQuestion } from './helpIndex'
import { HelpResults } from './HelpResults'
import { parseMarkdown } from './markdown'

const entries = guideEntries(
  { slug: '21-alerting', title: 'Alerting' },
  parseMarkdown(
    '# Alerting\n\n## Connect Slack\n\nAdd a webhook to the channel.\n\n## Lately\n\nWhat was sent.',
  ),
)

const shown = (find: string, rest: string | null = null): string => {
  const query = readQuestion(find)
  return renderToStaticMarkup(
    <HelpResults
      find={find}
      query={query}
      found={findInHelp(entries, query)}
      onOpen={() => undefined}
      rest={rest}
    />,
  )
}

describe('HelpResults', () => {
  it('shows the name, where it stands and the piece of text, with the words marked', () => {
    const html = shown('slack channel')
    expect(html).toContain('Connect <mark>Slack</mark>')
    expect(html).toContain('>Alerting<')
    expect(html).toContain('Add a webhook to the <mark>channel</mark>.')
    expect(html).toContain('1 result')
  })

  it('says when no place has every word', () => {
    expect(shown('slack lately')).toContain('No place has all of these words. These have some of them.')
  })

  it('says that nothing was found, with what was typed', () => {
    expect(shown(' kubernetes ')).toContain('Nothing in Help about “kubernetes”')
  })

  it('does not say so while the guides are on their way', () => {
    const html = shown('kubernetes', 'Loading')
    expect(html).toContain('Loading')
    expect(html).not.toContain('Nothing in Help')
  })
})
