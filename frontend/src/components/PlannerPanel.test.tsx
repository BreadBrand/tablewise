import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { PlannerPanel } from './PlannerPanel'

function renderPanel(props: Partial<React.ComponentProps<typeof PlannerPanel>> = {}) {
  const handlers = { onChange: vi.fn(), onRequestClearAndSwitch: vi.fn() }
  render(
    <PlannerPanel mode="grid" lock={null} recipeCount={0} {...handlers} {...props}>
      <p>panel body</p>
    </PlannerPanel>,
  )
  return handlers
}

describe('PlannerPanel', () => {
  it('shows what it is given as its body', () => {
    renderPanel()
    expect(screen.getByText('panel body')).toBeInTheDocument()
  })

  it('shows the planning switch in its header', () => {
    renderPanel({ mode: 'list' })
    expect(screen.getByRole('switch', { name: 'Plan this week as a list' })).toHaveAttribute('aria-checked', 'true')
  })

  it('counts recipes, singular and plural', () => {
    const { rerender } = render(
      <PlannerPanel mode="grid" lock={null} recipeCount={1} onChange={vi.fn()} onRequestClearAndSwitch={vi.fn()}>
        <p>x</p>
      </PlannerPanel>,
    )
    expect(screen.getByText('1 recipe')).toBeInTheDocument()
    rerender(
      <PlannerPanel mode="grid" lock={null} recipeCount={3} onChange={vi.fn()} onRequestClearAndSwitch={vi.fn()}>
        <p>x</p>
      </PlannerPanel>,
    )
    expect(screen.getByText('3 recipes')).toBeInTheDocument()
  })

  it('shows no lock text when the week is free', () => {
    renderPanel({ lock: null })
    expect(screen.queryByText(/This week has/)).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /switch to/ })).not.toBeInTheDocument()
  })

  it('names recipes as the reason and offers to clear them', () => {
    renderPanel({ lock: 'recipes' })

    expect(screen.getByRole('switch')).toHaveAttribute('aria-disabled', 'true')
    expect(screen.getByText('This week has recipes.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Clear the plan and list to switch to List' })).toBeInTheDocument()
  })

  it('names the grocery list as the reason when only a list locks the week', () => {
    renderPanel({ lock: 'groceryList' })

    expect(screen.getByText('This week has a grocery list built from recipes.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Delete the grocery list to switch to List' })).toBeInTheDocument()
  })

  it('offers the grid when a list week is locked', () => {
    renderPanel({ mode: 'list', lock: 'recipes' })

    expect(screen.getByRole('button', { name: 'Clear the plan and list to switch to Grid' })).toBeInTheDocument()
  })

  it('asks to clear and switch to the other mode', async () => {
    const user = userEvent.setup()
    const { onRequestClearAndSwitch } = renderPanel({ mode: 'grid', lock: 'recipes' })

    await user.click(screen.getByRole('button', { name: 'Clear the plan and list to switch to List' }))

    expect(onRequestClearAndSwitch).toHaveBeenCalledWith('list')
  })

  it('changes mode when the switch is used on a free week', async () => {
    const user = userEvent.setup()
    const { onChange } = renderPanel({ mode: 'grid', lock: null })

    await user.click(screen.getByRole('switch'))

    expect(onChange).toHaveBeenCalledWith('list')
  })
})
