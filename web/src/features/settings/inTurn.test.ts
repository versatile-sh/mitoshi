import { describe, expect, it } from 'vite-plus/test'
import { inTurn } from './inTurn'

let answer: () => void = () => undefined

describe('inTurn', () => {
  it('sends a change only after the answer to the one before', async () => {
    const said: string[] = []
    const first = inTurn(async () => {
      said.push('first is sent')
      await new Promise<void>((resolve) => (answer = resolve))
      said.push('first is answered')
    })
    const second = inTurn(async () => {
      said.push('second is sent')
    })
    await Promise.resolve()
    expect(said).toEqual(['first is sent'])
    answer()
    await Promise.all([first, second])
    expect(said).toEqual(['first is sent', 'first is answered', 'second is sent'])
  })

  it('goes on after one that failed', async () => {
    const failed = inTurn(async () => {
      throw new Error('refused')
    })
    const next = inTurn(async () => 'sent')
    await expect(failed).rejects.toThrow('refused')
    await expect(next).resolves.toBe('sent')
  })
})
