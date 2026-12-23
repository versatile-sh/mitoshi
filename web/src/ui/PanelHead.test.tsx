import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { PanelHead, type PanelHeadProps } from './PanelHead'

const metaOf = (props: PanelHeadProps): string | undefined =>
  /class="(cell-meta[^"]*)"/.exec(renderToStaticMarkup(<PanelHead {...props} />))?.[1]

const roomOf = (meta?: string): number =>
  Number(
    /--meta:([\d.]+)em/.exec(
      renderToStaticMarkup(<PanelHead title="Runs" meta={meta} metaReserve="000 of 000 runs" />),
    )?.[1],
  )

describe('PanelHead', () => {
  it('keeps a short count beside the title, also on a phone', () => {
    expect(metaOf({ title: 'By impact', meta: '45' })).toBe('cell-meta is-beside')
    expect(metaOf({ title: 'Recent runs', meta: '8 of 50' })).toBe('cell-meta is-beside')
  })

  it('leaves a longer line to stand under the title there, so that a control fits beside the title', () => {
    const actions = <button type="button">Sort</button>
    expect(metaOf({ title: 'Needs attention', meta: '13 still failing', actions })).toBe('cell-meta')
    expect(metaOf({ title: 'By impact', meta: <b>45</b> })).toBe('cell-meta')
  })

  it('keeps that line beside the title when the title has no control next to it', () => {
    expect(metaOf({ title: 'Tests with this error', meta: '1 test' })).toBe('cell-meta is-beside')
    expect(metaOf({ title: 'Results over time', meta: 'the newest 30 of 120 runs' })).toBe('cell-meta')
  })

  it('holds the place of a count that is still on its way at the line where the count will stand', () => {
    expect(metaOf({ title: 'By impact', metaReserve: '00' })).toBe('cell-meta is-reserved is-beside')
    expect(metaOf({ title: 'Results over time', metaReserve: 'the newest 00 of 000 runs' })).toBe(
      'cell-meta is-reserved',
    )
  })

  it('leaves a count on that line when a filter makes it shorter, so that nothing under it moves', () => {
    const metaReserve = '00 pull requests in 00 repositories'
    expect(metaOf({ title: 'Open pull requests', meta: '1 of 25', metaReserve })).toBe('cell-meta')
    expect(metaOf({ title: 'Open pull requests', meta: '1 of 25' })).toBe('cell-meta is-beside')
  })

  it('asks for the same room for a count as for its reserve, and for more when it is longer', () => {
    expect(roomOf('1 of 9 runs')).toBe(roomOf())
    expect(roomOf('12,000 of 120,000 runs')).toBeGreaterThan(roomOf())
  })
})
