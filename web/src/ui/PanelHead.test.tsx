import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { PanelHead, type PanelHeadProps } from './PanelHead'

const metaOf = (props: PanelHeadProps): string | undefined =>
  /class="(cell-meta[^"]*)"/.exec(renderToStaticMarkup(<PanelHead {...props} />))?.[1]

describe('PanelHead', () => {
  it('keeps a short count beside the title, also on a phone', () => {
    expect(metaOf({ title: 'By impact', meta: '45' })).toBe('cell-meta is-beside')
    expect(metaOf({ title: 'Recent runs', meta: '8 of 50' })).toBe('cell-meta is-beside')
  })

  it('leaves a longer line to stand under the title there, so that a control fits beside the title', () => {
    expect(metaOf({ title: 'Needs attention', meta: '13 still failing' })).toBe('cell-meta')
    expect(metaOf({ title: 'By impact', meta: <b>45</b> })).toBe('cell-meta')
  })

  it('holds the place of a count that is still on its way at the line where the count will stand', () => {
    expect(metaOf({ title: 'By impact', metaReserve: '00' })).toBe('cell-meta is-reserved is-beside')
    expect(metaOf({ title: 'Needs attention', metaReserve: '00 still failing' })).toBe(
      'cell-meta is-reserved',
    )
  })
})
