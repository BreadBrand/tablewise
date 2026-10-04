import { render } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { ArrowLeftIcon, ArrowRightIcon, MenuIcon } from './Icon'

describe('Icon', () => {
  it.each([
    ['MenuIcon', MenuIcon],
    ['ArrowLeftIcon', ArrowLeftIcon],
    ['ArrowRightIcon', ArrowRightIcon],
  ])('%s is a drawn shape with no text, hidden from screen readers', (_name, Component) => {
    const { container } = render(<Component />)

    const svg = container.querySelector('svg')
    expect(svg).toHaveAttribute('aria-hidden', 'true')
    expect(svg?.querySelector('path')).toHaveAttribute('d')
    expect(container).toHaveTextContent('')
  })
})
