package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

func readCatalogueFoods(t *testing.T, root string) map[string]*catalogueFood {
	t.Helper()
	f, err := os.Open(filepath.Join(root, "catalogue", "foods.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]*catalogueFood{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		food := &catalogueFood{}
		if err := json.Unmarshal(scanner.Bytes(), food); err != nil {
			t.Fatal(err)
		}
		out[food.ID] = food
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestDietChecks holds the diet rules to sources/diet-checks.jsonl: foods a person labelled from
// what each food is, with the diets it must carry and the ones it must not. One wrong tag fails,
// so a rule change that tags baked beans with pork as vegan can't land.
func TestDietChecks(t *testing.T) {
	root := filepath.Join("..", "..")
	rules, err := readDietRules(root)
	if err != nil {
		t.Fatal(err)
	}
	foods := readCatalogueFoods(t, root)
	f, err := os.Open(filepath.Join(root, "sources", "diet-checks.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	n := 0
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var check struct {
			ID    string   `json:"id"`
			Name  string   `json:"name"`
			Has   []string `json:"has"`
			Lacks []string `json:"lacks"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &check); err != nil {
			t.Fatal(err)
		}
		n++
		food, ok := foods[check.ID]
		if !ok || food.Name != check.Name {
			t.Errorf("%s (%s) isn't in the catalogue under that name", check.ID, check.Name)
			continue
		}
		var got []string
		for _, d := range rules.flags(food) {
			got = append(got, d.Flag)
		}
		for _, want := range check.Has {
			if !slices.Contains(got, want) {
				t.Errorf("%s: no %s (has %v)", check.Name, want, got)
			}
		}
		for _, not := range check.Lacks {
			if slices.Contains(got, not) {
				t.Errorf("%s: tagged %s, which it isn't", check.Name, not)
			}
		}
	}
	if n < 50 {
		t.Errorf("only %d checks", n)
	}
}

// TestDietRulesHoldTheirLimits: every flag in the catalogue is one the rules may give, inferred,
// and on a reference food; a survey food has none; and the safety flags are never there.
func TestDietRulesHoldTheirLimits(t *testing.T) {
	root := filepath.Join("..", "..")
	tagged := 0
	for _, food := range readCatalogueFoods(t, root) {
		if len(food.DietFlags) == 0 {
			continue
		}
		tagged++
		if !isReferenceFood(food) {
			t.Errorf("%s is a survey food with diet_flags", food.ID)
		}
		if !slices.ContainsFunc(food.Provenance.Sources, func(s sourceDoc) bool {
			return len(s.Name) > len(dietRulesNote) && s.Name[len(s.Name)-len(dietRulesNote):] == dietRulesNote
		}) {
			t.Errorf("%s doesn't say its diet_flags were worked out", food.ID)
		}
		for _, d := range food.DietFlags {
			if d.Basis != "inferred" || slices.Contains(neverWorkedOut, d.Flag) || !slices.Contains(dietOrder, d.Flag) {
				t.Errorf("%s: %+v", food.ID, d)
			}
		}
	}
	if tagged == 0 {
		t.Error("no food has diet_flags: run go run ./cmd/ofl catalogue refresh")
	}
}

func TestDietRuleReading(t *testing.T) {
	limit := 5.0
	rules := &dietRules{
		Never:          neverWorkedOut,
		NeutralPhrases: []string{"without salt"},
		PlantPhrases:   []string{"peanut butter"},
		Groups:         map[string][]string{"plants": {"Legumes and Legume Products"}},
		Words:          map[string][]string{"animal": {"butter", "salt", "egg"}},
		Diets: map[string][]dietRule{
			"vegan":      {{Groups: []string{"plants"}, Exclude: []string{"animal"}}},
			"vegetarian": {{SameAs: "vegan"}},
			"keto":       {{Groups: []string{"plants"}, MaxNetCarbsG: &limit}},
		},
	}
	if err := rules.check(); err != nil {
		t.Fatal(err)
	}
	food := func(name string, nutrients map[string]float64) *catalogueFood {
		return &catalogueFood{Name: name, NutrientsPer100g: nutrients, Category: &categoryDoc{Name: "Legumes and Legume Products", Scheme: "fdc", Basis: "inferred"},
			Provenance: provenanceDoc{Sources: []sourceDoc{{Name: "USDA FoodData Central, SR Legacy (2018-04)", ID: "1"}}}}
	}
	names := func(f *catalogueFood) []string {
		var out []string
		for _, d := range rules.flags(f) {
			out = append(out, d.Flag)
		}
		return out
	}
	// A phrase that names a plant food, and one that says something was left out, aren't the words in them.
	if got := names(food("Peanut butter, smooth, without salt", map[string]float64{"carbohydrate_g": 22})); !slices.Equal(got, []string{"vegan", "vegetarian"}) {
		t.Errorf("peanut butter: %v", got)
	}
	// "eggplant" isn't "egg": whole words only.
	if got := names(food("Eggplant, raw", map[string]float64{"carbohydrate_available_g": 2.9, "carbohydrate_g": 5.9})); !slices.Equal(got, []string{"vegan", "vegetarian", "keto"}) {
		t.Errorf("eggplant: %v", got)
	}
	if got := names(food("Beans, with butter", nil)); len(got) != 0 {
		t.Errorf("beans with butter, and no carbohydrate value: %v", got)
	}
	// A survey food takes nothing, whatever its name.
	survey := food("Eggplant, raw", map[string]float64{"carbohydrate_g": 1})
	survey.Category.Code = "6420"
	if got := names(survey); len(got) != 0 {
		t.Errorf("a survey food: %v", got)
	}
	// Applying twice leaves one note and the same flags.
	f := food("Eggplant, raw", map[string]float64{"carbohydrate_g": 1})
	applyDietRules(f, rules)
	applyDietRules(f, rules)
	if len(f.DietFlags) != 3 || len(f.Provenance.Sources) != 2 {
		t.Errorf("applied twice: %+v %+v", f.DietFlags, f.Provenance.Sources)
	}
	// No rule may give a safety flag.
	rules.Diets["gluten_free"] = []dietRule{{Groups: []string{"plants"}}}
	if err := rules.check(); err == nil {
		t.Error("a rule for gluten_free was accepted")
	}
}

// TestReferenceCategoriesCoverEveryTwin holds sources/reference-categories.jsonl to the catalogue:
// every survey record that shares its name with a reference food is listed under that food's
// FoodData Central ID, and nothing else is. A rebuild that finds a new twin fails here until
// someone states its category; unlisted, it would only go untagged.
func TestReferenceCategoriesCoverEveryTwin(t *testing.T) {
	root := filepath.Join("..", "..")
	rules, err := readDietRules(root)
	if err != nil {
		t.Fatal(err)
	}
	foods := readCatalogueFoods(t, root)
	twins := 0
	for id, food := range foods {
		if food.Category == nil || food.Category.Code == "" || referenceTwin(food) == "" {
			continue
		}
		twins++
		listed, ok := rules.reference[id]
		if !ok {
			t.Errorf("%s (%s) shares its name with reference food %s and isn't in sources/reference-categories.jsonl", id, food.Name, referenceTwin(food))
			continue
		}
		if strconv.Itoa(listed.FdcID) != referenceTwin(food) || listed.Name != food.Name {
			t.Errorf("%s: listed as %q under %d, the record is %q with twin %s", id, listed.Name, listed.FdcID, food.Name, referenceTwin(food))
		}
		if rules.category(food) != listed.Category {
			t.Errorf("%s: the rules read %q, the file says %q", id, rules.category(food), listed.Category)
		}
	}
	for id := range rules.reference {
		if food, ok := foods[id]; !ok || food.Category == nil || food.Category.Code == "" || referenceTwin(food) == "" {
			t.Errorf("%s is listed and isn't a survey record with a reference twin", id)
		}
	}
	if twins != len(rules.reference) {
		t.Errorf("%d twins in the catalogue, %d listed", twins, len(rules.reference))
	}
}
