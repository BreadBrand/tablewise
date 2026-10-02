import { render } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import bootHtml from '../../index.html?raw'
import { OvenLoader } from './OvenLoader'

const SHAPE_ATTRIBUTES = ['d', 'x', 'y', 'cx', 'cy', 'r', 'rx', 'width', 'height', 'x1', 'x2', 'y1', 'y2', 'viewBox']

function shapesOf(svg: Element) {
  return [svg, ...svg.querySelectorAll('*')].map((element) =>
    [element.tagName.toLowerCase(), ...SHAPE_ATTRIBUTES.map((name) => element.getAttribute(name) ?? '')].join('|'),
  )
}

describe('boot oven in index.html', () => {
  it('draws the same shapes as the React oven', () => {
    const bootSvg = new DOMParser().parseFromString(bootHtml, 'text/html').querySelector('.boot-oven svg')!
    const { container } = render(<OvenLoader />)

    expect(shapesOf(bootSvg)).toEqual(shapesOf(container.querySelector('svg')!))
  })
})
