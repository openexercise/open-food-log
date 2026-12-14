package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// dietOrder is the order a record lists its diet_flags in: the schema's.
var dietOrder = []string{"vegan", "vegetarian", "pescatarian", "gluten_free", "dairy_free", "halal", "kosher", "organic",
	"paleo", "keto", "carnivore", "low_carb", "low_fodmap"}

// neverWorkedOut are the diets people keep for an allergy or a rule (OFL section 5), and the ones
// no name or nutrient can show: no rule may give them.
var neverWorkedOut = []string{"gluten_free", "dairy_free", "halal", "kosher", "organic", "low_fodmap"}

// dietRulesNote ends the source that says a record's diet_flags were worked out.
const dietRulesNote = ": diet_flags worked out from the food's category, name and carbohydrate by sources/diet-rules.json"

type dietFlagDoc struct {
	Flag  string `json:"flag"`
	Basis string `json:"basis"`
}

// dietRule is one way a food takes a diet (sources/diet-rules.json says how each field reads).
type dietRule struct {
	SameAs         string   `json:"same_as,omitempty"`
	ExceptRule     *int     `json:"except_rule,omitempty"`
	Groups         []string `json:"groups,omitempty"`
	Categories     []string `json:"categories,omitempty"`
	NameStarts     []string `json:"name_starts,omitempty"`
	Exclude        []string `json:"exclude,omitempty"`
	ExcludeWords   []string `json:"exclude_words,omitempty"`
	ExcludePhrases []string `json:"exclude_phrases,omitempty"`
	KeepPhrases    []string `json:"keep_phrases,omitempty"`
	AllowWords     []string `json:"allow_words,omitempty"`
	MaxNetCarbsG   *float64 `json:"max_net_carbs_g,omitempty"`
}

type dietRules struct {
	Note           string                `json:"note"`
	Version        int                   `json:"version"`
	Never          []string              `json:"never"`
	NeutralPhrases []string              `json:"neutral_phrases"`
	PlantPhrases   []string              `json:"plant_phrases"`
	Groups         map[string][]string   `json:"groups"`
	Words          map[string][]string   `json:"words"`
	Diets          map[string][]dietRule `json:"diets"`

	// reference is sources/reference-categories.jsonl by record ID.
	reference map[string]referenceCategory
}

// referenceCategory is the FoodData Central food category of a record that is filed under a
// survey category because a survey food of the same name came first: the category its SR Legacy
// or Foundation Foods twin (fdc_id) has, which is the one the diet rules read.
type referenceCategory struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	FdcID    int    `json:"fdc_id"`
	Category string `json:"category"`
}

// readDietRules reads sources/diet-rules.json and refuses rules that name something they don't
// define, or that would work out a diet nobody may guess.
func readDietRules(root string) (*dietRules, error) {
	raw, err := os.ReadFile(filepath.Join(root, "sources", "diet-rules.json"))
	if err != nil {
		return nil, err
	}
	var r dietRules
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("sources/diet-rules.json: %w", err)
	}
	if err := r.check(); err != nil {
		return nil, err
	}
	r.reference, err = readReferenceCategories(root)
	return &r, err
}

// readReferenceCategories reads sources/reference-categories.jsonl.
func readReferenceCategories(root string) (map[string]referenceCategory, error) {
	raw, err := os.ReadFile(filepath.Join(root, "sources", "reference-categories.jsonl"))
	if err != nil {
		return nil, err
	}
	out := map[string]referenceCategory{}
	for i, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var c referenceCategory
		dec := json.NewDecoder(strings.NewReader(line))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&c); err != nil {
			return nil, fmt.Errorf("sources/reference-categories.jsonl line %d: %w", i+1, err)
		}
		if _, twice := out[c.ID]; twice || c.ID == "" || c.FdcID == 0 || c.Category == "" {
			return nil, fmt.Errorf("sources/reference-categories.jsonl line %d: %s needs an id of its own, an fdc_id and a category", i+1, c.ID)
		}
		out[c.ID] = c
	}
	return out, nil
}

func (r *dietRules) check() error {
	if !slices.Equal(r.Never, neverWorkedOut) {
		return fmt.Errorf("sources/diet-rules.json: never must list %v", neverWorkedOut)
	}
	for diet, rules := range r.Diets {
		if !slices.Contains(dietOrder, diet) {
			return fmt.Errorf("sources/diet-rules.json: %q isn't a diet Open Food Log names", diet)
		}
		if slices.Contains(neverWorkedOut, diet) {
			return fmt.Errorf("sources/diet-rules.json: %s is never worked out", diet)
		}
		for i, rule := range rules {
			where := fmt.Sprintf("sources/diet-rules.json: %s rule %d", diet, i)
			if rule.SameAs != "" {
				if _, ok := r.Diets[rule.SameAs]; !ok || rule.SameAs == diet {
					return fmt.Errorf("%s: same_as %q isn't another diet with rules", where, rule.SameAs)
				}
				continue
			}
			if len(rule.Groups)+len(rule.Categories) == 0 {
				return fmt.Errorf("%s names no category", where)
			}
			for _, g := range rule.Groups {
				if _, ok := r.Groups[g]; !ok {
					return fmt.Errorf("%s: no group %q", where, g)
				}
			}
			for _, w := range rule.Exclude {
				if _, ok := r.Words[w]; !ok {
					return fmt.Errorf("%s: no word list %q", where, w)
				}
			}
		}
	}
	return nil
}

var nameWord = regexp.MustCompile(`[a-z]+`)

// netCarbs is a food's carbohydrate without its fibre per 100 g, or its total carbohydrate where
// the record can't take fibre out: the higher number, so a food is never called low in
// carbohydrate on a value it lacks.
func netCarbs(food *catalogueFood) (float64, bool) {
	if v, ok := food.NutrientsPer100g["carbohydrate_available_g"]; ok {
		return v, true
	}
	v, ok := food.NutrientsPer100g["carbohydrate_g"]
	return v, ok
}

// holds says one rule gives the food its diet. depth stops same_as going round.
func (r *dietRules) holds(rule dietRule, food *catalogueFood, depth int) bool {
	if rule.SameAs != "" {
		if depth > len(r.Diets) {
			return false
		}
		for i, other := range r.Diets[rule.SameAs] {
			if rule.ExceptRule != nil && *rule.ExceptRule == i {
				continue
			}
			if r.holds(other, food, depth+1) {
				return true
			}
		}
		return false
	}
	categories := slices.Clone(rule.Categories)
	for _, g := range rule.Groups {
		categories = append(categories, r.Groups[g]...)
	}
	if !slices.Contains(categories, r.category(food)) {
		return false
	}
	name := strings.ToLower(food.Name)
	if len(rule.NameStarts) > 0 && !slices.ContainsFunc(rule.NameStarts, func(s string) bool { return strings.HasPrefix(name, s) }) {
		return false
	}
	if slices.ContainsFunc(rule.ExcludePhrases, func(p string) bool { return strings.Contains(name, p) }) {
		return false
	}
	for _, phrases := range [][]string{r.NeutralPhrases, r.PlantPhrases, rule.KeepPhrases} {
		for _, p := range phrases {
			name = strings.ReplaceAll(name, p, " ")
		}
	}
	for _, word := range nameWord.FindAllString(name, -1) {
		if slices.Contains(rule.AllowWords, word) {
			continue
		}
		if slices.Contains(rule.ExcludeWords, word) {
			return false
		}
		for _, list := range rule.Exclude {
			if slices.Contains(r.Words[list], word) {
				return false
			}
		}
	}
	if rule.MaxNetCarbsG != nil {
		if carbs, ok := netCarbs(food); !ok || carbs > *rule.MaxNetCarbsG {
			return false
		}
	}
	return true
}

// isReferenceFood says the record is one of FoodData Central's reference foods (SR Legacy,
// Foundation Foods): filed under a food category by name alone, or a survey food that a reference
// food has the very same name as ("Spinach, raw"), which the build files under the survey's
// numbered category. Any other survey food is a dish as someone ate it: what went into it isn't
// known, so it takes no diet.
func isReferenceFood(food *catalogueFood) bool {
	if food.Category == nil || food.Category.Scheme != "fdc" || food.Category.Name == "" {
		return false
	}
	return food.Category.Code == "" || referenceTwin(food) != ""
}

// referenceTwin is the FoodData Central ID of the SR Legacy or Foundation Foods record a survey
// record shares its name with, or "" when it has none.
func referenceTwin(food *catalogueFood) string {
	for _, s := range food.Provenance.Sources {
		for _, src := range sources {
			if src.key != "survey" && s.Name == src.label && s.ID != "" {
				return s.ID
			}
		}
	}
	return ""
}

// category is the food category the rules read: the record's own when it's filed by name alone,
// and for a survey record with a reference twin, the twin's (sources/reference-categories.jsonl).
// A twin the file doesn't list, or lists under another ID, has none, so the record takes no diet.
func (r *dietRules) category(food *catalogueFood) string {
	if !isReferenceFood(food) {
		return ""
	}
	if food.Category.Code == "" {
		return food.Category.Name
	}
	if c, ok := r.reference[food.ID]; ok && strconv.Itoa(c.FdcID) == referenceTwin(food) {
		return c.Category
	}
	return ""
}

// flags is the diets the rules give a food, in the schema's order, each inferred.
func (r *dietRules) flags(food *catalogueFood) []dietFlagDoc {
	if r.category(food) == "" {
		return nil
	}
	var out []dietFlagDoc
	for _, diet := range dietOrder {
		for _, rule := range r.Diets[diet] {
			if r.holds(rule, food, 0) {
				out = append(out, dietFlagDoc{Flag: diet, Basis: "inferred"})
				break
			}
		}
	}
	return out
}

// applyDietRules gives a record the diet_flags the rules work out, replacing any it had from an
// earlier run, and says so in its sources. It returns the flags given.
func applyDietRules(food *catalogueFood, rules *dietRules) []dietFlagDoc {
	food.DietFlags = nil
	food.Provenance.Sources = slices.DeleteFunc(food.Provenance.Sources, func(s sourceDoc) bool { return strings.HasSuffix(s.Name, dietRulesNote) })
	flags := rules.flags(food)
	if len(flags) == 0 {
		return nil
	}
	food.DietFlags = flags
	note := food.Provenance.Sources[0]
	for _, s := range food.Provenance.Sources {
		if s.ID != "" && !strings.Contains(s.Name, ": ") {
			note = s
			break
		}
	}
	note.Name += dietRulesNote
	food.Provenance.Sources = append(food.Provenance.Sources, note)
	return flags
}

// dietReport is the Attributes section's lines on diet_flags, counted from the records.
func dietReport(foods []*catalogueFood) string {
	counts, tagged, reference := map[string]int{}, 0, 0
	for _, food := range foods {
		if isReferenceFood(food) {
			reference++
		}
		if len(food.DietFlags) > 0 {
			tagged++
		}
		for _, d := range food.DietFlags {
			counts[d.Flag]++
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d of the %d reference foods (SR Legacy, Foundation Foods) have `diet_flags`, every one `inferred`: worked out from the food's category, name and carbohydrate by [`sources/diet-rules.json`](../sources/diet-rules.json), never stated by FoodData Central. Survey foods have none. A food without a flag is unknown, never unsuitable.\n\n", tagged, reference)
	b.WriteString("| Diet | Foods |\n| --- | --- |\n")
	for _, diet := range dietOrder {
		if n := counts[diet]; n > 0 {
			fmt.Fprintf(&b, "| `%s` | %d |\n", diet, n)
		}
	}
	fmt.Fprintf(&b, "\n`%s` are never worked out: people rely on them for an allergy or a rule they keep, or no name or number can show them.\n\n", strings.Join(neverWorkedOut, "`, `"))
	b.WriteString("No food has `allergens`, `ingredients_text`, `glycemic_index` or `glycemic_load`. FoodData Central's generic foods state none of them, and the catalogue has no other CC0 source that does.\n")
	return b.String()
}
