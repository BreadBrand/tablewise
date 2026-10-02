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
	ErrValidation = errors.New("validation failed")
	ErrNotFound   = errors.New("recipe not found")
	ErrForbidden  = errors.New("not permitted to modify this recipe")
	ErrInUse      = errors.New("recipe is used in a weekly plan")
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
	SourceType            string
	SourceURL             *string
	AttributionName       *string
	AttributionURL        *string
	MealTypes             []string
	Ingredients           []RecipeIngredient
}

type RecipeIngredient struct {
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
	MealTypes             []string
	Ingredients           []IngredientInput
	AttributionName       *string
	AttributionURL        *string
}

type Service struct {
	pool          *pgxpool.Pool
	identityQueue IdentityQueue
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

type IdentityQueue interface {
	Enqueue(ingredientIDs []uuid.UUID)
}

func (s *Service) WithIdentityQueue(q IdentityQueue) *Service {
	s.identityQueue = q
	return s
}

func (s *Service) enqueueIdentity(ingredientIDs []uuid.UUID) {
	if s.identityQueue == nil || len(ingredientIDs) == 0 {
		return
	}
	s.identityQueue.Enqueue(ingredientIDs)
}

func validationErrorf(format string, args ...interface{}) error {
	return fmt.Errorf("%w: %s", ErrValidation, fmt.Sprintf(format, args...))
}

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

func (s *Service) CreateImported(ctx context.Context, ownerUserID uuid.UUID, sourceURL string, input CreateInput) (Recipe, error) {
	return s.create(ctx, &ownerUserID, "imported", &sourceURL, input)
}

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

type ListFilter struct {
	MealType string
	Search   string
}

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
		if created {
			if _, err := identity.RecordRulesVerdicts(ctx, tx, ingredientID, canonicalName); err != nil {
				return nil, nil, err
			}
			newlyCreated = append(newlyCreated, ingredientID)
		}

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
