import { describe, expect, it } from 'vite-plus/test'
import settings from '../../../public/demo/settings.json'
import { detectorNames } from './types'

describe('the names of the checks', () => {
  it('are the ones the server gives them', () => {
    const said = Object.fromEntries(settings.detectors.map((d) => [d.id, d.name]))
    expect(detectorNames).toEqual(said)
  })
})
