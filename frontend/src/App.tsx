import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { AuthProvider } from './lib/AuthContext'
import { ProtectedRoute } from './components/ProtectedRoute'
import { HomeRoute } from './components/HomeRoute'
import { Layout } from './components/Layout'
import { SignupPage } from './pages/SignupPage'
import { LoginPage } from './pages/LoginPage'
import { RecipesLayout } from './pages/RecipesLayout'
import { RecipesEmptyState } from './pages/RecipesEmptyState'
import { RecipeDetailPane } from './pages/RecipeDetailPane'
import { RecipeFormPage } from './pages/RecipeFormPage'
import { PlannerPage } from './pages/PlannerPage'
import { GroceryListPage } from './pages/GroceryListPage'
import { SettingsPage } from './pages/SettingsPage'

function App() {
  return (
    <AuthProvider>
      <BrowserRouter>
        <Routes>
          {/* The landing page has its own header/footer -- it deliberately
              sits outside the app shell's Layout (dark nav, authenticated
              links), which wouldn't make sense for a logged-out visitor. */}
          <Route path="/" element={<HomeRoute />} />

          <Route element={<Layout />}>
            <Route path="/signup" element={<SignupPage />} />
            <Route path="/login" element={<LoginPage />} />

            <Route element={<ProtectedRoute />}>
              <Route path="/recipes" element={<RecipesLayout />}>
                <Route index element={<RecipesEmptyState />} />
                <Route path=":id" element={<RecipeDetailPane />} />
              </Route>
              <Route path="/recipes/new" element={<RecipeFormPage />} />
              <Route path="/recipes/:id/edit" element={<RecipeFormPage />} />
              <Route path="/planner" element={<PlannerPage />} />
              <Route path="/grocery-list/:planId" element={<GroceryListPage />} />
              <Route path="/settings" element={<SettingsPage />} />
            </Route>

            <Route path="*" element={<Navigate to="/" replace />} />
          </Route>
        </Routes>
      </BrowserRouter>
    </AuthProvider>
  )
}

export default App
