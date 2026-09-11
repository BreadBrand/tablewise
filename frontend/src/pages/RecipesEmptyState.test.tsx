import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { RecipesEmptyState } from './RecipesEmptyState'
import { useMediaQuery } from '../lib/useMediaQuery'

vi.mock('../lib/useMediaQuery', () => ({ useMediaQuery: vi.fn().mockReturnValue(false) }))

const mockedUseMediaQuery = vi.mocked(useMediaQuery)

describe('RecipesEmptyState', () => {
  it('prompts to select a recipe on desktop', () => {
    mockedUseMediaQuery.mockReturnValue(false)
    render(<RecipesEmptyState />)

    expect(screen.getByText('Select a recipe to view details.')).toBeInTheDocument()
  })

  it('prompts to open the browse drawer on mobile', () => {
    mockedUseMediaQuery.mockReturnValue(true)
    render(<RecipesEmptyState />)

    expect(screen.getByText('Tap the recipes icon to browse and select a recipe.')).toBeInTheDocument()
  })
})
