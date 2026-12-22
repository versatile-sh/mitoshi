import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { Chip } from './Chip'

describe('Chip', () => {
  it('cuts a long name with an ellipsis and keeps the whole of it in the title', () => {
    const html = renderToStaticMarkup(<Chip icon="branch">feat/a-very-long-branch-name</Chip>)
    expect(html).toContain('<span class="chip-text truncate" title="feat/a-very-long-branch-name">')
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
