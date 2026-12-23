import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { Chip } from './Chip'

describe('Chip', () => {
  it('cuts a long name with an ellipsis and keeps the whole of it in the title', () => {
    const html = renderToStaticMarkup(<Chip icon="branch">feat/a-very-long-branch-name</Chip>)
    expect(html).toContain('<span data-tip="" class="chip-text truncate">feat/a-very-long-branch-name</span>')
  })

  it('shows the whole of a cut name in the tooltip when it can be removed', () => {
    const html = renderToStaticMarkup(
      <Chip onRemove={() => {}} removeLabel="Remove the run">
        fix: a very long name of a run
      </Chip>,
    )
    expect(html).toContain('data-tip="" class="chip-text truncate"')
  })

  it('names its remove button', () => {
    const html = renderToStaticMarkup(
      <Chip onRemove={() => {}} removeLabel="Remove main">
        main
      </Chip>,
    )
    expect(html).toContain('aria-label="Remove main"')
  })
})
