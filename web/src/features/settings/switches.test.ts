import { describe, expect, it } from 'vite-plus/test'
import { settled, standing } from './switches'

describe('a switch that works at once', () => {
  const press = { on: false }

  it('stands as it was turned while that is saved, and no other one moves', () => {
    const turned = { PAR001: press }
    expect(standing(turned, 'PAR001', true)).toEqual({ on: false, refusal: '' })
    expect(standing(turned, 'CAC001', true)).toEqual({ on: true, refusal: '' })
  })

  it('follows what the server says once it is saved', () => {
    expect(settled({ PAR001: press }, 'PAR001', press, '')).toEqual({})
  })

  describe('when the server refuses', () => {
    it('goes back and says why, in its own row alone', () => {
      const turned = settled({ PAR001: press }, 'PAR001', press, 'Somebody else was faster.')
      expect(standing(turned, 'PAR001', true)).toEqual({ on: true, refusal: 'Somebody else was faster.' })
      expect(standing(turned, 'CAC001', true).refusal).toBe('')
    })

    it('has nothing left to say once it stands as it was asked, because somebody else did it', () => {
      const turned = settled({ PAR001: press }, 'PAR001', press, 'Somebody else was faster.')
      expect(standing(turned, 'PAR001', false)).toEqual({ on: false, refusal: '' })
    })
  })

  describe('when it was pressed again meanwhile', () => {
    it('stands as the last press left it, whatever the first answer was', () => {
      const again = { on: true }
      expect(settled({ PAR001: again }, 'PAR001', press, '')).toEqual({ PAR001: again })
      expect(settled({ PAR001: again }, 'PAR001', press, 'No.')).toEqual({ PAR001: again })
    })
  })
})
