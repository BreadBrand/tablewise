import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { PlanSlotCell, SLOT_DRAG_MIME } from './PlanSlotCell'
import { RECIPE_DRAG_MIME } from './RecipePicker'
import type { PlanSlot } from '../lib/api'

function slot(overrides: Partial<PlanSlot> = {}): PlanSlot {
  return {
    id: 's1',
    dayOfWeek: 1,
    mealType: 'breakfast',
    slotOrder: 0,
    recipe: { id: 'r1', title: 'Oatmeal' },
    servingsMultiplier: 1,
    ...overrides,
  }
}

// jsdom doesn't implement real HTML5 drag-and-drop, but React's onDrop
// handler runs off a plain synthetic event with a dataTransfer object, so a
// dispatched 'drop' DOM event carrying one exercises the real handler code.
function dispatchDrop(el: Element, recipeId: string) {
  const dataTransfer = {
    getData: (type: string) => (type === RECIPE_DRAG_MIME ? recipeId : ''),
    types: [RECIPE_DRAG_MIME],
  }
  const event = new Event('drop', { bubbles: true, cancelable: true }) as unknown as DragEvent
  Object.defineProperty(event, 'dataTransfer', { value: dataTransfer })
  el.dispatchEvent(event)
}

function dispatchSlotDrop(el: Element, slotId: string) {
  const dataTransfer = {
    getData: (type: string) => (type === SLOT_DRAG_MIME ? slotId : ''),
    types: [SLOT_DRAG_MIME],
  }
  const event = new Event('drop', { bubbles: true, cancelable: true }) as unknown as DragEvent
  Object.defineProperty(event, 'dataTransfer', { value: dataTransfer })
  el.dispatchEvent(event)
}

describe('PlanSlotCell', () => {
  it('renders each assigned slot with its recipe title', () => {
    render(
      <PlanSlotCell
        slots={[slot(), slot({ id: 's2', recipe: { id: 'r2', title: 'Toast' } })]}
        onAssign={vi.fn()}
        onUpdateServings={vi.fn()}
        onRemove={vi.fn()}
      />,
    )

    expect(screen.getByText('Oatmeal')).toBeInTheDocument()
    expect(screen.getByText('Toast')).toBeInTheDocument()
  })

  it('calls onAssign with the dropped recipe id', () => {
    const onAssign = vi.fn()
    const { container } = render(
      <PlanSlotCell slots={[]} onAssign={onAssign} onUpdateServings={vi.fn()} onRemove={vi.fn()} />,
    )

    dispatchDrop(container.firstChild as Element, 'r5')

    expect(onAssign).toHaveBeenCalledWith('r5')
  })

  it('commits the new multiplier on blur, not on every keystroke', async () => {
    const onUpdateServings = vi.fn()
    const user = userEvent.setup()
    render(
      <PlanSlotCell slots={[slot()]} onAssign={vi.fn()} onUpdateServings={onUpdateServings} onRemove={vi.fn()} />,
    )

    const input = screen.getByLabelText('Servings multiplier for Oatmeal')
    await user.clear(input)
    await user.type(input, '3')
    expect(onUpdateServings).not.toHaveBeenCalled()

    await user.tab()
    expect(onUpdateServings).toHaveBeenCalledWith('s1', 3)
  })

  it('reverts to the last known value on blur if left invalid (e.g. empty)', async () => {
    const onUpdateServings = vi.fn()
    const user = userEvent.setup()
    render(
      <PlanSlotCell slots={[slot()]} onAssign={vi.fn()} onUpdateServings={onUpdateServings} onRemove={vi.fn()} />,
    )

    const input = screen.getByLabelText('Servings multiplier for Oatmeal')
    await user.clear(input)
    await user.tab()

    expect(onUpdateServings).not.toHaveBeenCalled()
    expect(input).toHaveValue(1)
  })

  it('calls onRemove when the remove button is clicked', async () => {
    const onRemove = vi.fn()
    const user = userEvent.setup()
    render(<PlanSlotCell slots={[slot()]} onAssign={vi.fn()} onUpdateServings={vi.fn()} onRemove={onRemove} />)

    await user.click(screen.getByLabelText('Remove Oatmeal'))

    expect(onRemove).toHaveBeenCalledWith('s1')
  })

  it('has a disabled Add button when no recipe is selected', () => {
    render(
      <PlanSlotCell
        slots={[]}
        selectedRecipe={null}
        dayLabel="Sunday"
        mealTypeLabel="breakfast"
        onAssign={vi.fn()}
        onUpdateServings={vi.fn()}
        onRemove={vi.fn()}
      />,
    )

    expect(screen.getByRole('button', { name: /select a recipe to add to sunday breakfast/i })).toBeDisabled()
  })

  it('assigns the selected recipe when the Add button is activated (keyboard-accessible alternative to drag-and-drop)', async () => {
    const onAssign = vi.fn()
    const user = userEvent.setup()
    render(
      <PlanSlotCell
        slots={[]}
        selectedRecipe={{ id: 'r9', title: 'Pancakes' }}
        dayLabel="Sunday"
        mealTypeLabel="breakfast"
        onAssign={onAssign}
        onUpdateServings={vi.fn()}
        onRemove={vi.fn()}
      />,
    )

    const addButton = screen.getByRole('button', { name: /add pancakes to sunday breakfast/i })
    expect(addButton).toBeEnabled()
    await user.click(addButton)

    expect(onAssign).toHaveBeenCalledWith('r9')
  })

  it('calls onMove with the dragged slot id, not onAssign, when a placed slot is dropped', () => {
    const onAssign = vi.fn()
    const onMove = vi.fn()
    const { container } = render(
      <PlanSlotCell slots={[]} onAssign={onAssign} onUpdateServings={vi.fn()} onRemove={vi.fn()} onMove={onMove} />,
    )

    dispatchSlotDrop(container.firstChild as Element, 's7')

    expect(onMove).toHaveBeenCalledWith('s7')
    expect(onAssign).not.toHaveBeenCalled()
  })

  it('does not error when a slot is dropped and onMove was not passed', () => {
    const onAssign = vi.fn()
    const { container } = render(<PlanSlotCell slots={[]} onAssign={onAssign} onUpdateServings={vi.fn()} onRemove={vi.fn()} />)

    expect(() => dispatchSlotDrop(container.firstChild as Element, 's7')).not.toThrow()
    expect(onAssign).not.toHaveBeenCalled()
  })

  it('makes each placed slot draggable only when onMove is provided', () => {
    const { container: withMove } = render(
      <PlanSlotCell slots={[slot()]} onAssign={vi.fn()} onUpdateServings={vi.fn()} onRemove={vi.fn()} onMove={vi.fn()} />,
    )
    expect(withMove.querySelector('[draggable="true"]')).not.toBeNull()

    const { container: withoutMove } = render(
      <PlanSlotCell slots={[slot()]} onAssign={vi.fn()} onUpdateServings={vi.fn()} onRemove={vi.fn()} />,
    )
    expect(withoutMove.querySelector('[draggable="true"]')).toBeNull()
  })

  it('has a disabled Leftovers button when no options are available', () => {
    render(<PlanSlotCell slots={[]} onAssign={vi.fn()} onUpdateServings={vi.fn()} onRemove={vi.fn()} />)

    expect(screen.getByRole('button', { name: /leftovers/i })).toBeDisabled()
  })

  it('opens the leftovers picker and assigns the picked recipe', async () => {
    const onAssignLeftover = vi.fn()
    const user = userEvent.setup()
    render(
      <PlanSlotCell
        slots={[]}
        onAssign={vi.fn()}
        onUpdateServings={vi.fn()}
        onRemove={vi.fn()}
        leftoverOptions={[{ id: 'r1', title: 'Chili' }]}
        onAssignLeftover={onAssignLeftover}
      />,
    )

    const leftoverButton = screen.getByRole('button', { name: /leftovers/i })
    expect(leftoverButton).toBeEnabled()
    await user.click(leftoverButton)
    await user.click(screen.getByRole('button', { name: 'Chili' }))

    expect(onAssignLeftover).toHaveBeenCalledWith('r1')
    expect(screen.queryByRole('button', { name: 'Chili' })).not.toBeInTheDocument()
  })

  it('renders a Leftovers badge and omits the servings input for a leftover slot', () => {
    render(
      <PlanSlotCell
        slots={[slot({ isLeftover: true })]}
        onAssign={vi.fn()}
        onUpdateServings={vi.fn()}
        onRemove={vi.fn()}
      />,
    )

    expect(screen.getByText('Leftovers')).toBeInTheDocument()
    expect(screen.queryByLabelText('Servings multiplier for Oatmeal')).not.toBeInTheDocument()
  })

  it('supports rendering multiple slots (FR14: multiple snack assignments per day)', () => {
    render(
      <PlanSlotCell
        slots={[
          slot({ id: 's1', mealType: 'snack', recipe: { id: 'r1', title: 'Chips' } }),
          slot({ id: 's2', mealType: 'snack', recipe: { id: 'r2', title: 'Fruit' } }),
        ]}
        onAssign={vi.fn()}
        onUpdateServings={vi.fn()}
        onRemove={vi.fn()}
      />,
    )

    expect(screen.getByText('Chips')).toBeInTheDocument()
    expect(screen.getByText('Fruit')).toBeInTheDocument()
  })
})
