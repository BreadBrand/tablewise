// Package recipes implements recipe CRUD (FR6-FR8, FR11): the starter +
// user-owned recipe library, meal-type tagging, and ingredient-line entry
// with reuse-or-create semantics (FR7a).
package recipes

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tablewise/backend/internal/identity"
)

var (
	// ErrValidation wraps a specific, user-facing validation message —
	// callers should render err.Error() rather than a generic string.
	ErrValidation = errors.New("validation failed")
	ErrNotFound   = errors.New("recipe not found")
	ErrForbidden  = errors.New("not permitted to modify this recipe")
	// ErrInUse means the recipe couldn't be deleted because a plan_slots
	// row still references it (FK RESTRICT) -- the caller must remove it
	// from any weekly plan first.
	ErrInUse = errors.New("recipe is used in a weekly plan")
)

var validMealTypes = map[string]bool{
	"breakfast": true,
	"lunch":     true,
	"dinner":    true,
	"snack":     true,
}

type Recipe struct {
	ID                    uuid.UUID
	Title                 string
	Instructions          []string
	InstructionsNotNeeded bool
	Servings              int
	SourceType      string
	SourceURL       *string
	AttributionName *string
	AttributionURL  *string
	MealTypes       []string
	Ingredients     []RecipeIngredient
}

type RecipeIngredient struct {
	// IngredientID is the ingredient this line links to (the name grocery matching uses).
	// IngredientName is the recipe's own text for the line, which can differ from it. The edit
	// form sends the id back so saving does not re-resolve the line by its text.
	IngredientID   uuid.UUID
	IngredientName string
	Quantity       float64
	Unit           string
}

type IngredientInput struct {
	IngredientID   *uuid.UUID
	IngredientName string
	Quantity       float64
	Unit           string
}

type CreateInput struct {
	Title                 string
	Instructions          []string
	InstructionsNotNeeded bool
	Servings              int
	MealTypes       []string
	Ingredients     []IngredientInput
	AttributionName *string
	AttributionURL  *string
}

type Service struct {
	pool          *pgxpool.Pool
	identityQueue IdentityQueue
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

// IdentityQueue receives newly-created ingredient ids after a recipe save
// commits, for the background judge pipeline (*judge.Pipeline satisfies
// this structurally; recipes never imports judge).
type IdentityQueue interface {
	Enqueue(ingredientIDs []uuid.UUID)
}

// WithIdentityQueue attaches an IdentityQueue and returns the service for
// chaining. Optional: a nil queue makes enqueueing a no-op.
func (s *Service) WithIdentityQueue(q IdentityQueue) *Service {
	s.identityQueue = q
	return s
}

// enqueueIdentity hands newly-created ingredients to the background judge
// pipeline, if one is configured. Called only after a commit succeeds, so
// the pipeline never sees an ingredient from a save that rolled back.
func (s *Service) enqueueIdentity(ingredientIDs []uuid.UUID) {
	if s.identityQueue == nil || len(ingredientIDs) == 0 {
		return
	}
	s.identityQueue.Enqueue(ingredientIDs)
}

func validationErrorf(format string, args ...interface{}) error {
	return fmt.Errorf("%w: %s", ErrValidation, fmt.Sprintf(format, args...))
}

// nonBlankSteps filters out empty/whitespace-only instruction steps, so a
// list of blank strings is treated the same as no instructions at all.
func nonBlankSteps(steps []string) []string {
	result := make([]string, 0, len(steps))
	for _, s := range steps {
		if strings.TrimSpace(s) != "" {
			result = append(result, s)
		}
	}
	return result
}

func validateRecipeInput(title string, instructions []string, instructionsNotNeeded bool, servings int, mealTypes []string, ingredients []IngredientInput) error {
	if strings.TrimSpace(title) == "" {
		return validationErrorf("title is required")
	}
	if !instructionsNotNeeded && len(nonBlankSteps(instructions)) == 0 {
		return validationErrorf("instructions are required")
	}
	if servings <= 0 {
		return validationErrorf("servings must be greater than zero")
	}
	if len(mealTypes) == 0 {
		return validationErrorf("at least one meal type is required")
	}
	for _, mt := range mealTypes {
		if !validMealTypes[mt] {
			return validationErrorf("invalid meal type %q", mt)
		}
	}
	if len(ingredients) == 0 {
		return validationErrorf("at least one ingredient is required")
	}
	for i, ing := range ingredients {
		if ing.IngredientID == nil && strings.TrimSpace(ing.IngredientName) == "" {
			return validationErrorf("ingredient %d: ingredientId or ingredientName is required", i)
		}
		if ing.Quantity <= 0 {
			return validationErrorf("ingredient %d: quantity must be greater than zero", i)
		}
		if strings.TrimSpace(ing.Unit) == "" {
			return validationErrorf("ingredient %d: unit is required", i)
		}
	}
	return nil
}

func (s *Service) Create(ctx context.Context, ownerUserID uuid.UUID, input CreateInput) (Recipe, error) {
	return s.create(ctx, &ownerUserID, "manual", nil, input)
}

// CreateImported creates a recipe from a successfully parsed URL import
// (FR9). It's owned by ownerUserID like a manually-created recipe -- so
// FR8's existing edit/delete flow is how the user fixes any parsing
// quirks -- but tagged source_type 'imported' with sourceURL recorded, so
// the recipe detail view can show where it came from.
func (s *Service) CreateImported(ctx context.Context, ownerUserID uuid.UUID, sourceURL string, input CreateInput) (Recipe, error) {
	return s.create(ctx, &ownerUserID, "imported", &sourceURL, input)
}

// CreateStarter creates an ownerless, shared recipe (owner_user_id NULL,
// source_type 'starter') visible to every user — used for seeding the
// starter recipe set (FR6), never reachable through the authenticated
// recipe-creation endpoints.
func (s *Service) CreateStarter(ctx context.Context, input CreateInput) (Recipe, error) {
	return s.create(ctx, nil, "starter", nil, input)
}

func (s *Service) create(ctx context.Context, ownerUserID *uuid.UUID, sourceType string, sourceURL *string, input CreateInput) (Recipe, error) {
	if err := validateRecipeInput(input.Title, input.Instructions, input.InstructionsNotNeeded, input.Servings, input.MealTypes, input.Ingredients); err != nil {
		return Recipe{}, err
	}
	instructions := input.Instructions
	if input.InstructionsNotNeeded {
		instructions = nil
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Recipe{}, err
	}
	defer tx.Rollback(ctx)

	var recipe Recipe
	err = tx.QueryRow(ctx,
		`INSERT INTO recipes (owner_user_id, title, instructions, instructions_not_needed, servings, source_type, source_url, attribution_name, attribution_url)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		 RETURNING id, title, instructions, instructions_not_needed, servings, source_type, source_url, attribution_name, attribution_url`,
		ownerUserID, input.Title, instructions, input.InstructionsNotNeeded, input.Servings, sourceType, sourceURL, input.AttributionName, input.AttributionURL,
	).Scan(&recipe.ID, &recipe.Title, &recipe.Instructions, &recipe.InstructionsNotNeeded, &recipe.Servings, &recipe.SourceType, &recipe.SourceURL, &recipe.AttributionName, &recipe.AttributionURL)
	if err != nil {
		return Recipe{}, err
	}

	if err := insertMealTypes(ctx, tx, recipe.ID, input.MealTypes); err != nil {
		return Recipe{}, err
	}
	recipe.MealTypes = input.MealTypes

	ingredients, newlyCreated, err := insertIngredientLines(ctx, tx, recipe.ID, input.Ingredients)
	if err != nil {
		return Recipe{}, err
	}
	recipe.Ingredients = ingredients

	if err := tx.Commit(ctx); err != nil {
		return Recipe{}, err
	}

	s.enqueueIdentity(newlyCreated)
	return recipe, nil
}

// ListFilter narrows List's results. Both fields are optional; the zero
// value (empty strings) applies no filtering.
type ListFilter struct {
	MealType string
	Search   string
}

// List returns recipes visible to userID: their own plus the shared starter
// set, optionally filtered to a single meal type and/or a case-insensitive
// title substring. Ingredients are fetched in one follow-up query keyed on
// the resulting recipe ids rather than per recipe, avoiding an N+1 pattern
// for a library of any size.
func (s *Service) List(ctx context.Context, userID uuid.UUID, filter ListFilter) ([]Recipe, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT r.id, r.title, r.instructions, r.instructions_not_needed, r.servings, r.source_type, r.source_url,
		        r.attribution_name, r.attribution_url,
		        COALESCE(array_agg(DISTINCT mt.meal_type) FILTER (WHERE mt.meal_type IS NOT NULL), '{}')
		 FROM recipes r
		 LEFT JOIN recipe_meal_types mt ON mt.recipe_id = r.id
		 WHERE (r.owner_user_id IN (
		         SELECT hm2.user_id FROM household_members hm2
		         WHERE hm2.household_id = (SELECT household_id FROM household_members WHERE user_id = $1)
		       ) OR r.source_type = 'starter')
		   AND ($2 = '' OR EXISTS (
		         SELECT 1 FROM recipe_meal_types mt2
		         WHERE mt2.recipe_id = r.id AND mt2.meal_type = $2
		       ))
		   AND ($3 = '' OR r.title ILIKE '%' || $3 || '%')
		 GROUP BY r.id
		 ORDER BY r.created_at DESC`,
		userID, filter.MealType, filter.Search,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var recipeList []Recipe
	for rows.Next() {
		var r Recipe
		if err := rows.Scan(&r.ID, &r.Title, &r.Instructions, &r.InstructionsNotNeeded, &r.Servings, &r.SourceType, &r.SourceURL, &r.AttributionName, &r.AttributionURL, &r.MealTypes); err != nil {
			return nil, err
		}
		recipeList = append(recipeList, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	ingredientsByRecipe, err := s.loadIngredients(ctx, recipeIDs(recipeList))
	if err != nil {
		return nil, err
	}
	for i := range recipeList {
		recipeList[i].Ingredients = ingredientsByRecipe[recipeList[i].ID]
	}

	return recipeList, nil
}

// Get returns a single recipe visible to userID (their own, or a starter
// recipe), or ErrNotFound if it doesn't exist or isn't visible to them.
func (s *Service) Get(ctx context.Context, userID, recipeID uuid.UUID) (Recipe, error) {
	var r Recipe
	err := s.pool.QueryRow(ctx,
		`SELECT r.id, r.title, r.instructions, r.instructions_not_needed, r.servings, r.source_type, r.source_url,
		        r.attribution_name, r.attribution_url,
		        COALESCE(array_agg(DISTINCT mt.meal_type) FILTER (WHERE mt.meal_type IS NOT NULL), '{}')
		 FROM recipes r
		 LEFT JOIN recipe_meal_types mt ON mt.recipe_id = r.id
		 WHERE r.id = $1 AND (r.owner_user_id IN (
		         SELECT hm2.user_id FROM household_members hm2
		         WHERE hm2.household_id = (SELECT household_id FROM household_members WHERE user_id = $2)
		       ) OR r.source_type = 'starter')
		 GROUP BY r.id`,
		recipeID, userID,
	).Scan(&r.ID, &r.Title, &r.Instructions, &r.InstructionsNotNeeded, &r.Servings, &r.SourceType, &r.SourceURL, &r.AttributionName, &r.AttributionURL, &r.MealTypes)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Recipe{}, ErrNotFound
		}
		return Recipe{}, err
	}

	ingredientsByRecipe, err := s.loadIngredients(ctx, []uuid.UUID{r.ID})
	if err != nil {
		return Recipe{}, err
	}
	r.Ingredients = ingredientsByRecipe[r.ID]

	return r, nil
}

// Update replaces title/instructions/servings/meal-types/ingredients for a
// recipe owned by userID. Starter recipes (owner_user_id NULL) and other
// users' recipes both come back as ErrForbidden, matching the contract's
// "starter recipes are read-only" rule.
func (s *Service) Update(ctx context.Context, userID, recipeID uuid.UUID, input CreateInput) (Recipe, error) {
	if err := validateRecipeInput(input.Title, input.Instructions, input.InstructionsNotNeeded, input.Servings, input.MealTypes, input.Ingredients); err != nil {
		return Recipe{}, err
	}
	instructions := input.Instructions
	if input.InstructionsNotNeeded {
		instructions = nil
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Recipe{}, err
	}
	defer tx.Rollback(ctx)

	if err := s.checkOwnership(ctx, tx, userID, recipeID); err != nil {
		return Recipe{}, err
	}

	var recipe Recipe
	err = tx.QueryRow(ctx,
		`UPDATE recipes SET title = $1, instructions = $2, instructions_not_needed = $3, servings = $4,
		        attribution_name = $5, attribution_url = $6
		 WHERE id = $7
		 RETURNING id, title, instructions, instructions_not_needed, servings, source_type, source_url, attribution_name, attribution_url`,
		input.Title, instructions, input.InstructionsNotNeeded, input.Servings, input.AttributionName, input.AttributionURL, recipeID,
	).Scan(&recipe.ID, &recipe.Title, &recipe.Instructions, &recipe.InstructionsNotNeeded, &recipe.Servings, &recipe.SourceType, &recipe.SourceURL, &recipe.AttributionName, &recipe.AttributionURL)
	if err != nil {
		return Recipe{}, err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM recipe_meal_types WHERE recipe_id = $1`, recipeID); err != nil {
		return Recipe{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM recipe_ingredients WHERE recipe_id = $1`, recipeID); err != nil {
		return Recipe{}, err
	}

	if err := insertMealTypes(ctx, tx, recipeID, input.MealTypes); err != nil {
		return Recipe{}, err
	}
	recipe.MealTypes = input.MealTypes

	ingredients, newlyCreated, err := insertIngredientLines(ctx, tx, recipeID, input.Ingredients)
	if err != nil {
		return Recipe{}, err
	}
	recipe.Ingredients = ingredients

	if err := tx.Commit(ctx); err != nil {
		return Recipe{}, err
	}
	s.enqueueIdentity(newlyCreated)
	return recipe, nil
}

// Delete removes a recipe owned by userID; recipe_meal_types and
// recipe_ingredients rows cascade via their FK constraints.
func (s *Service) Delete(ctx context.Context, userID, recipeID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := s.checkOwnership(ctx, tx, userID, recipeID); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM recipes WHERE id = $1`, recipeID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return ErrInUse
		}
		return err
	}

	return tx.Commit(ctx)
}

func (s *Service) checkOwnership(ctx context.Context, tx pgx.Tx, userID, recipeID uuid.UUID) error {
	var ownerUserID *uuid.UUID
	err := tx.QueryRow(ctx, `SELECT owner_user_id FROM recipes WHERE id = $1`, recipeID).Scan(&ownerUserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if ownerUserID == nil {
		return ErrForbidden
	}
	var sameHousehold bool
	err = tx.QueryRow(ctx,
		`SELECT EXISTS (
		   SELECT 1 FROM household_members a
		   JOIN household_members b ON b.household_id = a.household_id
		   WHERE a.user_id = $1 AND b.user_id = $2
		 )`,
		userID, *ownerUserID,
	).Scan(&sameHousehold)
	if err != nil {
		return err
	}
	if !sameHousehold {
		return ErrForbidden
	}
	return nil
}

type IngredientMatch struct {
	ID   uuid.UUID
	Name string
}

// SearchIngredients backs FR7a's "did you mean X?" suggestion: a
// case-insensitive substring match against existing ingredient names, so a
// user typing "flour" is offered "all-purpose flour" etc. to reuse rather
// than creating a near-duplicate. An empty query returns no results rather
// than the entire ingredients table.
func (s *Service) SearchIngredients(ctx context.Context, query string) ([]IngredientMatch, error) {
	if query == "" {
		return []IngredientMatch{}, nil
	}

	rows, err := s.pool.Query(ctx,
		`SELECT id, name FROM ingredients WHERE name ILIKE '%' || $1 || '%' ORDER BY name LIMIT 10`,
		query,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	results := []IngredientMatch{}
	for rows.Next() {
		var m IngredientMatch
		if err := rows.Scan(&m.ID, &m.Name); err != nil {
			return nil, err
		}
		results = append(results, m)
	}
	return results, rows.Err()
}

func recipeIDs(recipes []Recipe) []uuid.UUID {
	ids := make([]uuid.UUID, len(recipes))
	for i, r := range recipes {
		ids[i] = r.ID
	}
	return ids
}

func (s *Service) loadIngredients(ctx context.Context, recipeIDs []uuid.UUID) (map[uuid.UUID][]RecipeIngredient, error) {
	result := make(map[uuid.UUID][]RecipeIngredient, len(recipeIDs))
	if len(recipeIDs) == 0 {
		return result, nil
	}

	rows, err := s.pool.Query(ctx,
		`SELECT ri.recipe_id, ri.ingredient_id, ri.raw_text, ri.quantity, u.name
		 FROM recipe_ingredients ri
		 JOIN units u ON u.id = ri.unit_id
		 WHERE ri.recipe_id = ANY($1)
		 ORDER BY ri.recipe_id, ri.display_order`,
		recipeIDs,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var recipeID uuid.UUID
		var ri RecipeIngredient
		if err := rows.Scan(&recipeID, &ri.IngredientID, &ri.IngredientName, &ri.Quantity, &ri.Unit); err != nil {
			return nil, err
		}
		result[recipeID] = append(result[recipeID], ri)
	}
	return result, rows.Err()
}

func insertMealTypes(ctx context.Context, tx pgx.Tx, recipeID uuid.UUID, mealTypes []string) error {
	for _, mt := range mealTypes {
		_, err := tx.Exec(ctx,
			`INSERT INTO recipe_meal_types (recipe_id, meal_type) VALUES ($1, $2)`,
			recipeID, mt,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func insertIngredientLines(ctx context.Context, tx pgx.Tx, recipeID uuid.UUID, lines []IngredientInput) ([]RecipeIngredient, []uuid.UUID, error) {
	result := make([]RecipeIngredient, 0, len(lines))
	var newlyCreated []uuid.UUID

	for i, line := range lines {
		ingredientID, canonicalName, created, err := resolveIngredient(ctx, tx, line)
		if err != nil {
			return nil, nil, err
		}
		// A brand-new ingredient is compared with the rest of the catalogue by the rules, in the same
		// transaction: a "same" verdict for every ingredient that differs only in preparation.
		if created {
			if _, err := identity.RecordRulesVerdicts(ctx, tx, ingredientID, canonicalName); err != nil {
				return nil, nil, err
			}
			newlyCreated = append(newlyCreated, ingredientID)
		}

		// The line shows what the recipe says, verbatim; the ingredient row
		// (canonicalName) is only what grocery matching uses. A line linked to an
		// existing ingredient with no typed text falls back to that ingredient's
		// name, so the stored text is never empty.
		lineText := line.IngredientName
		if lineText == "" {
			lineText = canonicalName
		}

		unitID, unitName, err := resolveUnit(ctx, tx, line.Unit)
		if err != nil {
			return nil, nil, err
		}

		_, err = tx.Exec(ctx,
			`INSERT INTO recipe_ingredients (recipe_id, ingredient_id, quantity, unit_id, display_order, raw_text)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			recipeID, ingredientID, line.Quantity, unitID, i, lineText,
		)
		if err != nil {
			return nil, nil, err
		}

		result = append(result, RecipeIngredient{
			IngredientID:   ingredientID,
			IngredientName: lineText,
			Quantity:       line.Quantity,
			Unit:           unitName,
		})
	}

	return result, newlyCreated, nil
}

// resolveIngredient implements FR7a: a confirmed ingredientId reuses that
// row; otherwise the ingredient is upserted by name, so the unique
// constraint on ingredients.name naturally reuses an existing row with a
// matching name instead of erroring. created reports whether this call
// inserted the row (an upsert onto an existing name does not count).
func resolveIngredient(ctx context.Context, tx pgx.Tx, line IngredientInput) (id uuid.UUID, name string, created bool, err error) {
	if line.IngredientID != nil {
		err := tx.QueryRow(ctx, `SELECT name FROM ingredients WHERE id = $1`, *line.IngredientID).Scan(&name)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return uuid.UUID{}, "", false, validationErrorf("ingredientId %q does not exist", *line.IngredientID)
			}
			return uuid.UUID{}, "", false, err
		}
		return *line.IngredientID, name, false, nil
	}

	err = tx.QueryRow(ctx,
		`INSERT INTO ingredients (name) VALUES ($1)
		 ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
		 RETURNING id, (xmax = 0)`,
		line.IngredientName,
	).Scan(&id, &created)
	if err != nil {
		return uuid.UUID{}, "", false, err
	}
	return id, line.IngredientName, created, nil
}

// resolveUnit looks up a unit by name/abbreviation (case-insensitive), and
// auto-creates one if nothing matches -- cooking vocabulary is open-ended
// (slice, clove, can, stick, sprig, ...), so requiring every term to be
// pre-seeded meant recipe entry would keep 400ing on the next uncommon word
// (see BUG-5, docs/bugs.md). Same reasoning as resolveIngredient below
// auto-creating an unrecognized ingredient name instead of erroring.
//
// A brand-new unit defaults to unit_type 'count' / conversion_to_base 1 --
// there's no way to infer a real conversion factor from just a name, and
// count units never participate in cross-type (volume/weight) merging
// anyway. If it later needs to merge across unit types, a density can be
// set the normal way via the grocery list's unit-conflict resolution once
// it actually appears mixed with another unit type.
func resolveUnit(ctx context.Context, tx pgx.Tx, unit string) (uuid.UUID, string, error) {
	var id uuid.UUID
	var name string
	err := tx.QueryRow(ctx,
		`SELECT id, name FROM units WHERE lower(name) = lower($1) OR lower(abbreviation) = lower($1) LIMIT 1`,
		unit,
	).Scan(&id, &name)
	if err == nil {
		return id, name, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.UUID{}, "", err
	}

	err = tx.QueryRow(ctx,
		`INSERT INTO units (name, abbreviation, unit_type, conversion_to_base)
		 VALUES ($1, $1, 'count', 1)
		 ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
		 RETURNING id, name`,
		unit,
	).Scan(&id, &name)
	if err != nil {
		return uuid.UUID{}, "", err
	}
	return id, name, nil
}
