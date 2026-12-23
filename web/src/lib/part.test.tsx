import { Suspense } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { prerender } from 'react-dom/static'
import { describe, expect, it, vi } from 'vite-plus/test'
import { part } from './part'

const Hello = ({ to }: { to: string }) => <p>Hello {to}</p>

const drawn = (Part: (props: { to: string }) => React.ReactNode): string =>
  renderToStaticMarkup(
    <Suspense fallback={<i>waits</i>}>
      <Part to="you" />
    </Suspense>,
  )

const settled = async (Part: (props: { to: string }) => React.ReactNode): Promise<string> => {
  const { prelude } = await prerender(
    <Suspense fallback={<i>waits</i>}>
      <Part to="you" />
    </Suspense>,
    { onError: () => undefined },
  )
  return (await new Response(prelude).text()).replaceAll(/<!--.*?-->/g, '')
}

describe('a component whose code loads apart', () => {
  it('waits in the nearest Suspense while its code is not here', () => {
    const Part = part(
      async () => ({ Hello }),
      (m) => m.Hello,
    )
    expect(Part.isWarm()).toBe(false)
    expect(drawn(Part)).toContain('waits')
  })

  it('draws at once, without the placeholder, when its code was brought before', async () => {
    const load = vi.fn(async () => ({ Hello }))
    const Part = part(load, (m) => m.Hello)
    await Part.warm()
    expect(Part.isWarm()).toBe(true)
    expect(drawn(Part)).toBe('<p>Hello you</p>')
    expect(load).toHaveBeenCalledTimes(1)
  })

  it('stays cold when its code could not be brought, so that it can be asked for again', async () => {
    const load = vi.fn(async () => ({ Hello })).mockRejectedValueOnce(new Error('gone'))
    const Part = part(load, (m) => m.Hello)
    await expect(Part.warm()).rejects.toThrow('gone')
    expect(Part.isWarm()).toBe(false)
    await Part.warm()
    expect(Part.isWarm()).toBe(true)
  })

  it('asks for its code anew when it is drawn again after a failure, so that "Try again" does something', async () => {
    const load = vi.fn(async () => ({ Hello })).mockRejectedValueOnce(new Error('gone'))
    const Part = part(load, (m) => m.Hello)
    expect(await settled(Part)).toContain('waits')
    expect(await settled(Part)).toBe('<p>Hello you</p>')
    expect(load).toHaveBeenCalledTimes(2)
  })
})
