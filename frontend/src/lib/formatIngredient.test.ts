import { describe, expect, it } from 'vitest'
import { formatIngredientLine } from './formatIngredient'

describe('formatIngredientLine', () => {
  it('omits the unit entirely for count-based "piece" ingredients', () => {
    expect(formatIngredientLine(6, 'piece', 'large eggs')).toBe('6 large eggs')
  })

  it('is case-insensitive when detecting "piece"', () => {
    expect(formatIngredientLine(1, 'Piece', 'onion')).toBe('1 onion')
  })

  it('keeps a real unit singular at quantity 1', () => {
    expect(formatIngredientLine(1, 'cup', 'milk')).toBe('1 cup milk')
    expect(formatIngredientLine(1, 'tablespoon', 'butter')).toBe('1 tablespoon butter')
  })

  it('pluralizes a real unit at quantities other than 1', () => {
    expect(formatIngredientLine(5, 'tablespoon', 'butter')).toBe('5 tablespoons butter')
    expect(formatIngredientLine(2, 'cup', 'flour')).toBe('2 cups flour')
    expect(formatIngredientLine(0.5, 'teaspoon', 'salt')).toBe('0.5 teaspoons salt')
    expect(formatIngredientLine(0, 'gram', 'sugar')).toBe('0 grams sugar')
  })
})
