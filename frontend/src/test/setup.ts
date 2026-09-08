import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { afterEach } from 'vitest'

// @testing-library/react's automatic afterEach(cleanup) only registers
// itself when a global `afterEach` exists, which requires Vitest's
// `test.globals: true`. We don't enable globals (prefer explicit imports in
// test files), so register cleanup explicitly instead.
afterEach(() => {
  cleanup()
})
