import { describe, expect, it } from 'vitest'
import type { GroceryList, GroceryListItem } from './api'
import { describeDiff, diffGroceryList } from './diffGroceryList'

function item(id: string, name: string, overrides: Partial<GroceryListItem> = {}): GroceryListItem {
  return {
    id,
    ingredientName: name,
    quantity: 1,
    unit: 'cup',
    isChecked: false,
    isManual: false,
    quantityUpdatedSinceChecked: false,
    ...overrides,
  }
}

function list(...items: GroceryListItem[]): GroceryList {
  return { id: 'l1', generatedAt: '2026-09-06T12:00:00Z', status: 'unresolved', approvedAt: null, stale: false, autoRegenerate: false, autoMerges: [], items }
}

describe('diffGroceryList', () => {
  it('finds nothing when the lists are the same', () => {
    const l = list(item('1', 'flour'))
    expect(diffGroceryList(l, l)).toEqual({ added: [], removed: [], changed: [], unitChanged: [] })
  })

  it('reports added and removed items', () => {
    const diff = diffGroceryList(list(item('1', 'flour')), list(item('2', 'milk')))
    expect(diff.added.map((i) => i.id)).toEqual(['2'])
    expect(diff.removed.map((i) => i.id)).toEqual(['1'])
    expect(diff.changed).toEqual([])
  })

  it('reports a checked-state change, returning the new version of the item', () => {
    const diff = diffGroceryList(list(item('1', 'flour')), list(item('1', 'flour', { isChecked: true })))
    expect(diff.changed).toHaveLength(1)
    expect(diff.changed[0].isChecked).toBe(true)
  })

  it('reports a quantity or unit change', () => {
    expect(diffGroceryList(list(item('1', 'flour')), list(item('1', 'flour', { quantity: 3 }))).changed).toHaveLength(1)
    expect(diffGroceryList(list(item('1', 'flour')), list(item('1', 'flour', { unit: 'gram' }))).changed).toHaveLength(1)
  })

  it('reports unitChanged only for a unit change', () => {
    const base = list(item('1', 'flour'))
    expect(diffGroceryList(base, list(item('1', 'flour', { unit: 'gram' }))).unitChanged.map((i) => i.id)).toEqual(['1'])
    expect(diffGroceryList(base, list(item('1', 'flour', { isChecked: true }))).unitChanged).toEqual([])
    expect(diffGroceryList(base, list(item('1', 'flour', { quantity: 3 }))).unitChanged).toEqual([])
  })

  it('does not report added items as unitChanged', () => {
    expect(diffGroceryList(list(), list(item('1', 'flour'))).unitChanged).toEqual([])
  })

  it('does not report a change for fields it does not track', () => {
    const diff = diffGroceryList(list(item('1', 'flour')), list(item('1', 'flour', { quantityUpdatedSinceChecked: true })))
    expect(diff.changed).toEqual([])
  })
})

describe('describeDiff', () => {
  const none = { added: [], removed: [], changed: [], unitChanged: [] }

  it('is null when nothing was added or removed', () => {
    expect(describeDiff(none)).toBeNull()
  })

  it('names a single added or removed item, capitalized', () => {
    expect(describeDiff({ ...none, added: [item('1', 'milk')] })).toBe('Milk added')
    expect(describeDiff({ ...none, removed: [item('1', 'eggs')] })).toBe('Eggs removed')
  })

  it('counts several items', () => {
    expect(describeDiff({ ...none, added: [item('1', 'a'), item('2', 'b'), item('3', 'c')] })).toBe('3 items added')
  })

  it('combines adds and removes', () => {
    expect(describeDiff({ ...none, added: [item('1', 'milk')], removed: [item('2', 'a'), item('3', 'b')] })).toBe(
      'Milk added. 2 items removed',
    )
  })

  it('gives no toast for check-offs alone (highlight only)', () => {
    expect(describeDiff({ ...none, changed: [item('1', 'milk', { isChecked: true })] })).toBeNull()
  })
})
