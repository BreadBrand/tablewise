import { act, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { Toast } from './Toast'

describe('Toast', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  it('always renders a polite live region, empty when there is no toast', () => {
    render(<Toast toast={null} onDismiss={vi.fn()} />)

    const region = screen.getByRole('status')
    expect(region).toHaveAttribute('aria-live', 'polite')
    expect(region).toBeEmptyDOMElement()
  })

  it('shows the message', () => {
    render(<Toast toast={{ id: 1, text: 'Milk added' }} onDismiss={vi.fn()} />)
    expect(screen.getByRole('status')).toHaveTextContent('Milk added')
  })

  it('dismisses itself after 4 seconds, naming which toast it was', () => {
    const onDismiss = vi.fn()
    render(<Toast toast={{ id: 7, text: 'Milk added' }} onDismiss={onDismiss} />)

    act(() => {
      vi.advanceTimersByTime(3_999)
    })
    expect(onDismiss).not.toHaveBeenCalled()

    act(() => {
      vi.advanceTimersByTime(1)
    })
    expect(onDismiss).toHaveBeenCalledWith(7)
  })

  it('restarts the timer when a new toast replaces the old one', () => {
    const onDismiss = vi.fn()
    const { rerender } = render(<Toast toast={{ id: 1, text: 'one' }} onDismiss={onDismiss} />)

    act(() => {
      vi.advanceTimersByTime(3_000)
    })
    rerender(<Toast toast={{ id: 2, text: 'two' }} onDismiss={onDismiss} />)
    act(() => {
      vi.advanceTimersByTime(3_000)
    })
    expect(onDismiss).not.toHaveBeenCalled() // the first toast's timer was cancelled

    act(() => {
      vi.advanceTimersByTime(1_000)
    })
    expect(onDismiss).toHaveBeenCalledWith(2)
  })

  it('does not restart the timer when onDismiss is recreated (stays stable to toast id)', () => {
    const { rerender } = render(
      <Toast toast={{ id: 1, text: 'one' }} onDismiss={vi.fn()} />
    )

    act(() => {
      vi.advanceTimersByTime(3_000)
    })
    const secondOnDismiss = vi.fn()
    rerender(
      <Toast toast={{ id: 1, text: 'one' }} onDismiss={secondOnDismiss} />
    )

    act(() => {
      vi.advanceTimersByTime(1_000)
    })
    expect(secondOnDismiss).toHaveBeenCalledWith(1)
  })

  it('does not restart the timer when a toast with the same id is recreated, uses latest onDismiss', () => {
    const firstOnDismiss = vi.fn()
    const { rerender } = render(
      <Toast toast={{ id: 1, text: 'one' }} onDismiss={firstOnDismiss} />
    )

    act(() => {
      vi.advanceTimersByTime(3_000)
    })
    const secondOnDismiss = vi.fn()
    rerender(
      <Toast toast={{ id: 1, text: 'one' }} onDismiss={secondOnDismiss} />
    )

    act(() => {
      vi.advanceTimersByTime(1_000)
    })
    expect(firstOnDismiss).not.toHaveBeenCalled()
    expect(secondOnDismiss).toHaveBeenCalledWith(1)
  })
})
