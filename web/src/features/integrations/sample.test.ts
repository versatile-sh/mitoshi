import { describe, expect, it } from 'vite-plus/test'
import alerting from '../../../public/demo/alerting.json'
import integrations from '../../../public/demo/integrations.json'

const named = (sinks: readonly { id: string }[]): string[] => sinks.map((sink) => sink.id)

describe('the sample data', () => {
  it('has the same destinations on Integrations as on Alerting', () => {
    expect(named(integrations.sinks)).toEqual(named(alerting.sinks))
  })
})
