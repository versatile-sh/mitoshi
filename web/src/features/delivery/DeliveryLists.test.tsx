import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import demo from '../../../public/demo/delivery.json'
import { createStore } from '../../app/store'
import { readDelivery } from './delivery'
import { DeliveryLists, listOf, type DeliveryListsProps } from './DeliveryLists'

vi.stubGlobal('location', { pathname: '/', search: '' })

const drawn = (more: Partial<DeliveryListsProps>): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <DeliveryLists
        data={readDelivery(demo)}
        report={undefined}
        personal={{ chosen: false, kept: false }}
        list="deploys"
        offered={['deploys', 'changes']}
        size="fill"
        lines={[]}
        csv=""
        onChoose={() => undefined}
        onList={() => undefined}
        {...more}
      />
    </Provider>,
  )

describe('the list of Delivery', () => {
  it('starts with the repositories, and with the deploys of the only one', () => {
    expect(listOf(undefined, false)).toBe('repositories')
    expect(listOf(undefined, true)).toBe('deploys')
    expect(listOf('repositories', true)).toBe('deploys')
    expect(listOf('failures', true)).toBe('failures')
  })

  it('offers no choice where its place holds one list', () => {
    expect(drawn({})).toMatch(/Changes \d/)
    expect(drawn({ list: 'repositories', offered: ['repositories'] })).not.toMatch(/Repositories \d/)
  })
})
