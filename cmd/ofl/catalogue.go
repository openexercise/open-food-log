package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// A source is one FoodData Central download. Earlier sources win when two describe a food by
// the same name: Foundation Foods are the newest laboratory data, survey foods (FNDDS) carry the
// portions people report, and SR Legacy (2018) fills the rest.
type source struct {
	key, file, field, label string
}

var sources = []source{
	{"foundation", "FoodData_Central_foundation_food_json_2026-10-29.json", "FoundationFoods", "USDA FoodData Central, Foundation Foods (2026-10-29)"},
	{"survey", "surveyDownload.json", "SurveyFoods", "USDA FoodData Central, FNDDS survey foods (2024-10-31)"},
	{"sr", "FoodData_Central_sr_legacy_food_json_2018-04.json", "SRLegacyFoods", "USDA FoodData Central, SR Legacy (2018-04)"},
}

// fallbacks are nutrient numbers read when a food lacks the vocabulary's own: Foundation Foods
// often report energy only by Atwater factors (958 specific, 957 general), fat as NLEA total fat,
// carbohydrate by summation, sugars and fibre by newer methods.
var fallbacks = map[string][]string{
	"energy_kcal":    {"958", "957"},
	"fat_g":          {"298"},
	"carbohydrate_g": {"205.2"},
	"sugars_g":       {"269.3"},
	"fiber_g":        {"293"},
}

type fdcFood struct {
	FdcID       int    `json:"fdcId"`
	Description string `json:"description"`
	// FoodCode is a survey food's FNDDS food code, which other USDA databases go by.
	FoodCode     foodCode `json:"foodCode"`
	FoodCategory struct {
		Description string `json:"description"`
	} `json:"foodCategory"`
	WweiaFoodCategory struct {
		Description string `json:"wweiaFoodCategoryDescription"`
	} `json:"wweiaFoodCategory"`
	FoodAttributes []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"foodAttributes"`
	FoodNutrients []struct {
		Nutrient struct {
			Number   string `json:"number"`
			UnitName string `json:"unitName"`
		} `json:"nutrient"`
		Amount *float64 `json:"amount"`
	} `json:"foodNutrients"`
	FoodPortions []struct {
		Amount      *float64 `json:"amount"`
		MeasureUnit struct {
			Name string `json:"name"`
		} `json:"measureUnit"`
		Modifier           string  `json:"modifier"`
		PortionDescription string  `json:"portionDescription"`
		GramWeight         float64 `json:"gramWeight"`
	} `json:"foodPortions"`
}

type catalogueFood struct {
	Schema           string             `json:"$schema"`
	ID               string             `json:"id"`
	Name             string             `json:"name"`
	Kind             string             `json:"kind"`
	Aliases          []aliasDoc         `json:"aliases,omitempty"`
	NutrientsPer100g map[string]float64 `json:"nutrients_per_100g"`
	DensityGPerML    float64            `json:"density_g_per_ml,omitempty"`
	Portions         []portionDoc       `json:"portions,omitempty"`
	Category         *categoryDoc       `json:"category,omitempty"`
	DietFlags        []dietFlagDoc      `json:"diet_flags,omitempty"`
	Identifiers      map[string]int     `json:"identifiers"`
	Provenance       provenanceDoc      `json:"provenance"`
}

type categoryDoc struct {
	Name   string `json:"name"`
	Code   string `json:"code,omitempty"`
	Scheme string `json:"scheme"`
	Basis  string `json:"basis"`
}

type portionDoc struct {
	ID        string  `json:"id"`
	Label     string  `json:"label"`
	Grams     float64 `json:"grams"`
	IsDefault bool    `json:"is_default,omitempty"`
}

type provenanceDoc struct {
	Sources   []sourceDoc `json:"sources"`
	License   string      `json:"license"`
	Generated []string    `json:"generated,omitempty"`
	Review    string      `json:"review"`
}

type sourceDoc struct {
	Name        string `json:"name"`
	ID          string `json:"id,omitempty"`
	URL         string `json:"url,omitempty"`
	License     string `json:"license,omitempty"`
	RetrievedAt string `json:"retrieved_at,omitempty"`
}

const retrieved = "2026-11-12"

var (
	nonSlug = regexp.MustCompile(`[^a-z0-9]+`)
	// brandWords are runs of capitals: SR Legacy names its branded and chain-restaurant records
	// that way (KRAFT, ON THE BORDER, McDONALD'S). Branded foods come by barcode instead.
	brandWords = regexp.MustCompile(`[A-Z]{3,}`)
	// notBrands are capitalised words SR Legacy uses for generic foods.
	notBrands = map[string]bool{"USDA": true, "BBQ": true, "UHT": true, "NFS": true, "RTE": true, "NFSMI": true}
)

func isBranded(name string) bool {
	for _, w := range brandWords.FindAllString(name, -1) {
		if !notBrands[w] {
			return true
		}
	}
	return false
}

func slug(s string) string {
	return strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

// buildCatalogue reads the FoodData Central downloads in dir and writes catalogue/foods.jsonl
// and catalogue/REPORT.md under root.
func buildCatalogue(dir, root string) error {
	vocab, err := readVocabulary(root)
	if err != nil {
		return err
	}
	byID := map[string]*catalogueFood{}
	type counts struct{ read, kept, branded, empty, noEnergy, merged, noPortions, density int }
	liquids, noDensity := 0, []string{}
	fped, err := readFPED(root)
	if err != nil {
		return err
	}
	foodCodes := map[int]string{}
	report := map[string]*counts{}
	for _, src := range sources {
		foods, err := readSource(filepath.Join(dir, src.file), src.field)
		if err != nil {
			return err
		}
		c := &counts{read: len(foods)}
		report[src.key] = c
		if src.key == "survey" {
			if err := writeFoodCodes(root, foods); err != nil {
				return err
			}
			for _, f := range foods {
				if f.FoodCode != "" {
					foodCodes[f.FdcID] = string(f.FoodCode)
				}
			}
		}
		for _, f := range foods {
			if src.key == "sr" && isBranded(f.Description) {
				c.branded++
				continue
			}
			nutrients := mapNutrients(f, vocab)
			if len(nutrients) == 0 {
				c.empty++
				continue
			}
			// Energy is what people log food for; a record without it is left out rather than
			// given a number its source doesn't state.
			if _, ok := nutrients["energy_kcal"]; !ok {
				c.noEnergy++
				continue
			}
			id := "ofc:" + slug(f.Description)
			sd := sourceDoc{Name: src.label, ID: strconv.Itoa(f.FdcID), URL: fmt.Sprintf("https://fdc.nal.usda.gov/food-details/%d/nutrients", f.FdcID), License: "CC0-1.0", RetrievedAt: retrieved}
			if existing, ok := byID[id]; ok {
				// The same name from a later source: noted, not merged into the numbers.
				existing.Provenance.Sources = append(existing.Provenance.Sources, sd)
				c.merged++
				continue
			}
			food := &catalogueFood{
				Schema: "https://openfoodlog.org/schema/v0/food.json", ID: id, Name: f.Description, Kind: "generic",
				NutrientsPer100g: nutrients, Portions: portions(f), Category: category(f),
				Identifiers: map[string]int{"fdc_id": f.FdcID},
				Provenance:  provenanceDoc{Sources: []sourceDoc{sd}, License: "CC0-1.0", Review: "unreviewed"},
			}
			if worked := deriveNutrients(nutrients); len(worked) > 0 {
				ws := sd
				ws.Name = src.label + ": " + strings.Join(worked, ", ") + workedOutNote
				food.Provenance.Sources = append(food.Provenance.Sources, ws)
			}
			dropPlaceholderPortions(food)
			if len(food.Portions) == 0 {
				c.noPortions++
			}
			if isLiquid(f) {
				liquids++
				if d, how, ok := density(f, food); ok {
					food.DensityGPerML = d
					ds := sd
					ds.Name = src.label + ": density_g_per_ml from " + how
					food.Provenance.Sources = append(food.Provenance.Sources, ds)
					c.density++
				} else {
					noDensity = append(noDensity, food.Name+": "+how)
				}
			}
			byID[id] = food
			c.kept++
		}
	}

	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	model, err := readModelAliases(root)
	if err != nil {
		return err
	}
	curated, err := readCuratedAliases(root)
	if err != nil {
		return err
	}
	names := map[string]string{}
	for id, food := range byID {
		names[id] = food.Name
	}
	if err := checkCurated(curated, names); err != nil {
		return err
	}
	sorted := make([]*catalogueFood, 0, len(ids))
	for _, id := range ids {
		sorted = append(sorted, byID[id])
	}
	withheld, err := readWithheld(root)
	if err != nil {
		return err
	}
	if err := checkWithheld(withheld, curated); err != nil {
		return err
	}
	model = soleModelAliases(sorted, curated, model, withheld)
	// Added sugars go on before the aliases, as `ofl catalogue refresh` applies them, so a build
	// and a refresh give the same records.
	sugars := addSugars(sorted, foodCodes, fped)
	diets, err := readDietRules(root)
	if err != nil {
		return err
	}
	var aliases aliasCounts
	withAliases := 0
	for _, id := range ids {
		applyDietRules(byID[id], diets)
		got := attachAliases(byID[id], curated, model)
		aliases.add(got)
		if got.total() > 0 {
			withAliases++
		}
	}
	out := filepath.Join(root, "catalogue")
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	file, err := os.Create(filepath.Join(out, "foods.jsonl"))
	if err != nil {
		return err
	}
	w := bufio.NewWriter(file)
	for _, id := range ids {
		line, err := json.Marshal(byID[id])
		if err != nil {
			return err
		}
		w.Write(line)
		w.WriteByte('\n')
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}

	var b strings.Builder
	b.WriteString("# Catalogue report\n\nWhat `ofl catalogue` did with the FoodData Central downloads, retrieved " + retrieved + ".\n\n")
	b.WriteString("| Source | Read | Kept | Same name as an earlier source | Branded, left out | No nutrients, left out | No energy, left out | Kept without portions |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for _, src := range sources {
		c := report[src.key]
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d | %d | %d | %d |\n", src.label, c.read, c.kept, c.merged, c.branded, c.empty, c.noEnergy, c.noPortions)
	}
	b.WriteString("\n" + aliasReport(len(ids), withAliases, aliases) + "\n")
	withDensity := 0
	for _, src := range sources {
		withDensity += report[src.key].density
	}
	fmt.Fprintf(&b, "\n## Densities\n\n%d foods are liquids by their FoodData Central category and name; %d have a `density_g_per_ml`, from a measured specific gravity or one of their own volume portions (each record's `provenance.sources` says which):\n\n", liquids, withDensity)
	b.WriteString("| Source | With a density |\n| --- | --- |\n")
	for _, src := range sources {
		fmt.Fprintf(&b, "| %s | %d |\n", src.label, report[src.key].density)
	}
	sort.Strings(noDensity)
	fmt.Fprintf(&b, "\n%d liquids have no density, and why:\n\n", len(noDensity))
	for _, name := range noDensity {
		b.WriteString("- " + name + "\n")
	}
	b.WriteString(nutrientReport(vocab, sorted, sugars))
	if err := os.WriteFile(filepath.Join(out, "REPORT.md"), []byte(b.String()), 0o644); err != nil {
		return err
	}
	fmt.Printf("catalogue: %d foods\n", len(ids))
	return nil
}

func readSource(path, field string) ([]fdcFood, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var foods []fdcFood
	if err := json.Unmarshal(doc[field], &foods); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return foods, nil
}

type vocabEntry struct {
	Key  string  `json:"key"`
	Unit string  `json:"unit"`
	FDC  *string `json:"fdc_nutrient_number"`
}

func readVocabulary(root string) ([]vocabEntry, error) {
	raw, err := os.ReadFile(filepath.Join(root, "schema", "v0", "nutrients.json"))
	if err != nil {
		return nil, err
	}
	var v struct {
		Nutrients []vocabEntry `json:"nutrients"`
	}
	return v.Nutrients, json.Unmarshal(raw, &v)
}

// mapNutrients reads each vocabulary nutrient by its FoodData Central number, then its fallbacks,
// keeping only amounts reported in the vocabulary's unit. Nothing missing is filled in.
func mapNutrients(f fdcFood, vocab []vocabEntry) map[string]float64 {
	have := map[string]float64{}
	units := map[string]string{}
	for _, n := range f.FoodNutrients {
		if n.Amount == nil || math.IsNaN(*n.Amount) || *n.Amount < 0 {
			continue
		}
		have[n.Nutrient.Number] = *n.Amount
		units[n.Nutrient.Number] = strings.ToLower(n.Nutrient.UnitName)
	}
	out := map[string]float64{}
	for _, v := range vocab {
		if v.FDC == nil {
			continue
		}
		for _, number := range append([]string{*v.FDC}, fallbacks[v.Key]...) {
			if amount, ok := have[number]; ok && units[number] == strings.ToLower(v.Unit) {
				out[v.Key] = amount
				break
			}
		}
	}
	return out
}

// portions turns FoodData Central's measures into named portions. A survey food's "Quantity not
// specified" is the amount to assume when a person names the food without one, so it's the default.
func portions(f fdcFood) []portionDoc {
	var out []portionDoc
	seen := map[string]int{}
	for _, p := range f.FoodPortions {
		if p.GramWeight <= 0 {
			continue
		}
		label, isDefault := "", false
		switch {
		case p.PortionDescription != "" && p.PortionDescription != "Quantity not specified":
			if strings.HasPrefix(p.PortionDescription, "Guideline amount") {
				continue
			}
			label = p.PortionDescription
		case p.PortionDescription == "Quantity not specified":
			label, isDefault = "Quantity not specified", true
		default:
			amount := 1.0
			if p.Amount != nil && *p.Amount > 0 {
				amount = *p.Amount
			}
			unit := p.MeasureUnit.Name
			switch unit {
			case "undetermined", "":
				unit = ""
			case "RACC":
				unit = "serving (RACC)"
			}
			label = strings.TrimSpace(strings.Join(strings.Fields(strconv.FormatFloat(amount, 'f', -1, 64)+" "+unit), " "))
			if p.Modifier != "" {
				if unit == "" {
					label += " " + p.Modifier
				} else {
					label += ", " + p.Modifier
				}
			}
		}
		id := slug(label)
		if id == "" {
			continue
		}
		if n := seen[id]; n > 0 {
			seen[id]++
			id = fmt.Sprintf("%s-%d", id, n+1)
		} else {
			seen[id] = 1
		}
		out = append(out, portionDoc{ID: id, Label: label, Grams: p.GramWeight, IsDefault: isDefault})
	}
	return out
}
