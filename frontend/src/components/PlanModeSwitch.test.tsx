import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { PlanModeSwitch } from './PlanModeSwitch'

function renderSwitch(props: Partial<React.ComponentProps<typeof PlanModeSwitch>> = {}) {
  const onChange = vi.fn()
  render(<PlanModeSwitch mode="grid" locked={false} onChange={onChange} {...props} />)
  return { onChange, control: screen.getByRole('switch', { name: 'Plan this week as a list' }) }
}

describe('PlanModeSwitch', () => {
  it('is off for a grid week and on for a list week', () => {
    const grid = renderSwitch({ mode: 'grid' })
    expect(grid.control).toHaveAttribute('aria-checked', 'false')
  })

  it('is on for a list week', () => {
    const list = renderSwitch({ mode: 'list' })
    expect(list.control).toHaveAttribute('aria-checked', 'true')
  })

  it('shows both labels', () => {
    renderSwitch()
    expect(screen.getByText('Grid')).toBeInTheDocument()
    expect(screen.getByText('List')).toBeInTheDocument()
  })

  it('asks for the list when a grid week is clicked', async () => {
    const user = userEvent.setup()
    const { onChange, control } = renderSwitch({ mode: 'grid' })

    await user.click(control)

    expect(onChange).toHaveBeenCalledWith('list')
  })

  it('asks for the grid when a list week is clicked', async () => {
    const user = userEvent.setup()
    const { onChange, control } = renderSwitch({ mode: 'list' })

    await user.click(control)

    expect(onChange).toHaveBeenCalledWith('grid')
  })

  it('toggles from the keyboard', async () => {
    const user = userEvent.setup()
    const { onChange, control } = renderSwitch()

    control.focus()
    await user.keyboard(' ')

    expect(onChange).toHaveBeenCalledWith('list')
  })

  it('does nothing when locked, and says it is disabled', async () => {
    const user = userEvent.setup()
    const { onChange, control } = renderSwitch({ locked: true })

    expect(control).toHaveAttribute('aria-disabled', 'true')
    await user.click(control)

    expect(onChange).not.toHaveBeenCalled()
  })

  it('is not marked disabled when the week is free to switch', () => {
    const { control } = renderSwitch({ locked: false })
    expect(control).not.toHaveAttribute('aria-disabled')
  })
})
