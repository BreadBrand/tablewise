// Command seed loads the starter recipe set (docs/starter-recipes-seed.json)
// into the database as ownerless, shared recipes (source_type = 'starter').
// Safe to re-run: a recipe already present (matched by title among existing
// starter recipes) is skipped rather than duplicated.
package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"tablewise/backend/internal/config"
	"tablewise/backend/internal/db"
	"tablewise/backend/internal/recipes"
)

type seedFile struct {
	Recipes []seedRecipe `json:"recipes"`
}

type seedRecipe struct {
	Title           string           `json:"title"`
	Instructions    []string         `json:"instructions"`
	Servings        int              `json:"servings"`
	MealTypes       []string         `json:"mealTypes"`
	AttributionName *string          `json:"attributionName"`
	AttributionURL  *string          `json:"attributionUrl"`
	Ingredients     []seedIngredient `json:"ingredients"`
}

type seedIngredient struct {
	IngredientName string  `json:"ingredientName"`
	Quantity       float64 `json:"quantity"`
	Unit           string  `json:"unit"`
}

func main() {
	filePath := flag.String("file", "../docs/starter-recipes-seed.json", "path to the starter recipe seed JSON")
	densitiesPath := flag.String("densities-file", "seeds/ingredient_densities.csv", "path to the ingredient densities CSV")
	flag.Parse()

	_ = godotenv.Load("../.env", ".env")

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("loading config: %v", err)
	}

	ctx := context.Background()
	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connecting to database: %v", err)
	}
	defer pool.Close()

	data, err := os.ReadFile(*filePath)
	if err != nil {
		log.Fatalf("reading %s: %v", *filePath, err)
	}

	var seed seedFile
	if err := json.Unmarshal(data, &seed); err != nil {
		log.Fatalf("parsing %s: %v", *filePath, err)
	}

	svc := recipes.NewService(pool)

	var created, skipped, failed int
	for _, r := range seed.Recipes {
		var exists bool
		err := pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM recipes WHERE title = $1 AND source_type = 'starter')`,
			r.Title,
		).Scan(&exists)
		if err != nil {
			log.Fatalf("checking for existing recipe %q: %v", r.Title, err)
		}
		if exists {
			fmt.Printf("skip  (already seeded): %s\n", r.Title)
			skipped++
			continue
		}

		ingredients := make([]recipes.IngredientInput, len(r.Ingredients))
		for i, ing := range r.Ingredients {
			ingredients[i] = recipes.IngredientInput{
				IngredientName: ing.IngredientName,
				Quantity:       ing.Quantity,
				Unit:           ing.Unit,
			}
		}

		_, err = svc.CreateStarter(ctx, recipes.CreateInput{
			Title:           r.Title,
			Instructions:    r.Instructions,
			Servings:        r.Servings,
			MealTypes:       r.MealTypes,
			Ingredients:     ingredients,
			AttributionName: r.AttributionName,
			AttributionURL:  r.AttributionURL,
		})
		if err != nil {
			fmt.Printf("FAIL  %s: %v\n", r.Title, err)
			failed++
			continue
		}

		fmt.Printf("added: %s\n", r.Title)
		created++
	}

	fmt.Printf("\n%d created, %d skipped, %d failed (of %d total)\n", created, skipped, failed, len(seed.Recipes))

	densityCreated, densitySkipped, densityFailed := seedDensities(ctx, pool, *densitiesPath)
	fmt.Printf("\n%d densities set, %d skipped (ingredient not found), %d failed\n", densityCreated, densitySkipped, densityFailed)

	if failed > 0 || densityFailed > 0 {
		os.Exit(1)
	}
}

// seedDensities loads backend/seeds/ingredient_densities.csv into
// ingredient_densities, matching by exact ingredient name. An ingredient
// that doesn't exist yet (e.g. no recipe has referenced it) is skipped, not
// created -- ingredient_densities.ingredient_id can't point at nothing.
func seedDensities(ctx context.Context, pool *pgxpool.Pool, path string) (created, skipped, failed int) {
	f, err := os.Open(path)
	if err != nil {
		log.Fatalf("reading %s: %v", path, err)
	}
	defer f.Close()

	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		log.Fatalf("parsing %s: %v", path, err)
	}
	if len(rows) == 0 {
		return 0, 0, 0
	}

	header := rows[0]
	nameCol, densityCol := -1, -1
	for i, h := range header {
		switch h {
		case "ingredient_name":
			nameCol = i
		case "grams_per_milliliter":
			densityCol = i
		}
	}
	if nameCol == -1 || densityCol == -1 {
		log.Fatalf("%s: missing ingredient_name/grams_per_milliliter column", path)
	}

	for _, row := range rows[1:] {
		name := row[nameCol]
		density, err := strconv.ParseFloat(row[densityCol], 64)
		if err != nil {
			fmt.Printf("FAIL  density for %s: %v\n", name, err)
			failed++
			continue
		}

		var ingredientID string
		err = pool.QueryRow(ctx, `SELECT id FROM ingredients WHERE name = $1`, name).Scan(&ingredientID)
		if err != nil {
			skipped++
			continue
		}

		_, err = pool.Exec(ctx,
			`INSERT INTO ingredient_densities (ingredient_id, grams_per_milliliter) VALUES ($1, $2)
			 ON CONFLICT (ingredient_id) DO UPDATE SET grams_per_milliliter = EXCLUDED.grams_per_milliliter`,
			ingredientID, density,
		)
		if err != nil {
			fmt.Printf("FAIL  density for %s: %v\n", name, err)
			failed++
			continue
		}
		fmt.Printf("density set: %s -> %g g/mL\n", name, density)
		created++
	}

	return created, skipped, failed
}
