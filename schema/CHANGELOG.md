# Changelog

## Unreleased

- **MCP profile: a rough amount can be marked.** `log_meal`, `update_meal` (an item's `amount`, and
  `add_items`) and the saved-meal and recipe tools' items take `amount.estimated: true` when the person gave
  the amount roughly ("a splash", "about a cup") and the assistant chose the number; the server marks it as
  an `estimates` pointer, as `meal.json` does. Leaving the amount out still assumes the default portion.
  Additive: an optional input member.

- **v0.6: more diets, and diets on recipes and meals.** `diet_flags` gains `paleo`, `keto`,
  `carnivore`, `pescatarian`, `low_carb` and `low_fodmap`. A recipe and a saved meal may state
  `diet_flags`, and a meal may carry ones its producer worked out from its items: a flag every
  item's food carries, `inferred` unless every one declares it (section 5; worked cases in
  `diet-vectors.json`). A person's tag on their own food is `declared`. The flag list is now
  `food.json#/$defs/diet_flags`, which the other schemas refer to. Additive.

- **v0.5: who wrote it.** `source.kind` gains `a2a` (an agent over A2A) and `device` (a watch or scale
  writing on its own), as an Open Workout Schema workout's `source` does (OWS 0.3): the two standards'
  `source` is the same definition. Additive.

- The API core carries the published schemas instead of its own copies, which had drifted (`date` required
  where `meal.json` takes `eaten_at` or `date`, `Food.kind` missing `restaurant` and `supplement`, no `x-`
  members, no `media`, `previous_ids` or `replaced_by`). Meal, MealItem, Food, FoodNutrients, FoodAmount,
  FoodLabel, AttributeBasis, Recipe, SavedMeal, Targets, Target and OFLExport are now `meal.json`,
  `food.json`, `recipe.json`, `saved-meal.json`, `targets.json` and `log.json` as published, copied in
  so the core stays one file, with the fields a server always returns added to `required`; what else those
  files define is named `OFL<File><Def>` (`OFLMealSource`, `OFLFoodPortion`). IDs drop `format: uuid`,
  since the schemas call them opaque. Responses are unchanged; a generated client sees the new members.

- SPEC section 13 says the schemas validate producers: a reader MUST NOT reject a document for a member,
  nutrient key or enum value it doesn't know, nor validate a later version's document against its own
  schemas, and it keeps `estimates` pointers at members it doesn't know. Clarifies the reader rule; no
  schema changes.
- The API core's meal write takes any JSON pointer in `estimates` (it took only `/items/{index}/amount`,
  `grams` or `nutrients`), keeps it and reads it back, as `meal.json` allows. Loosens an input; additive.

- The API core's header and description name the reference implementation Health by Mighty instead of
  Lifterclub. Its routes and schemas are unchanged.

- The reference server and agent's own text names them Health by Mighty instead of Lifterclub: the MCP
  profile's `extension_instructions`, and the A2A agent card's name, provider and Lifterclub-profile skill
  descriptions (the provider is now Mighty), with both profiles' READMEs. The core tools, skills and
  schemas are unchanged.

## v0.4 draft, 2026-11-21

Thirty-three more nutrient keys, 52 to 85, for what food composition tables report beyond a label.
Only additions: every v0.3 document stays valid, and a v0.3 reader ignores the keys it doesn't know.

- **v0.4: amino acids.** `tryptophan_g`, `threonine_g`, `isoleucine_g`, `leucine_g`, `lysine_g`,
  `methionine_g`, `cystine_g`, `phenylalanine_g`, `tyrosine_g`, `valine_g`, `arginine_g`,
  `histidine_g`, `alanine_g`, `aspartic_acid_g`, `glutamic_acid_g`, `glycine_g`, `proline_g` and
  `serine_g`, parts of `protein_g` (FoodData Central 501 to 518). `cystine_g` is cystine (INFOODS
  `CYS`), not cysteine. `alanine_g` is INFOODS `ALA`; `ala_g` stays alpha-linolenic acid.
- **v0.4: individual sugars.** `sucrose_g`, `glucose_g`, `fructose_g`, `lactose_g`, `maltose_g` and
  `galactose_g`, parts of `sugars_g`.
- **v0.4: two fatty acids.** `la_g`, linoleic acid (18:2 n-6 c,c), and `dpa_g`, the n-3
  docosapentaenoic acid, parts of `polyunsaturated_fat_g` beside `ala_g`, `epa_g` and `dha_g`.
- **v0.4: retinol and carotenoids.** `retinol_ug`, `beta_carotene_ug`, `alpha_carotene_ug`,
  `beta_cryptoxanthin_ug`, `lycopene_ug` and `lutein_zeaxanthin_ug`. Retinol and the three
  provitamin A carotenoids are parts of what `vitamin_a_rae_ug` already counts and are never added
  to it. `lutein_zeaxanthin_ug` has no single INFOODS tagname.
- **v0.4: fluoride.** `fluoride_ug`.
- Section 4 says a part is never added to its whole, and names the three traps (`la_g`, `ala_g` and
  `alanine_g`; `cystine_g`). None of the new keys has a Health Connect or HealthKit field.
- `food.json`'s nutrients take the new keys, so they are valid wherever nutrients are: a food's
  values, a label, a meal item, a recipe, a target. The API core's `FoodNutrients` lists them too.
- The reference server's extensions: `read_food_label` (MCP) takes an optional `front_image`, and
  `read-food-label` (A2A) an optional second raw part, a photo of the package's front, read in the
  same call for the product's name and brand as printed there. Profile only: no schema or core
  changes.

## v0.3 draft, 2026-11-17

A person's own foods for packaged products, labels worked out the same way everywhere, and
`create_food` in the MCP core. Only additions: every v0.2 document stays valid.

- **v0.3: barcodes on a person's own foods.** A `custom` food may carry `gtin` and `brand` for a
  product the person entered themselves (section 5); it stays `custom`, since its numbers are the
  person's. Resolving a `gtin:` reference for a person answers with their own food first, under its
  `usr:` ID, before any product database, and never for anyone else (section 3).
- **v0.3: a food from its label.** Section 5 says how a label's `nutrients_per_serving` become the
  food's values: per 100 g over the serving's grams (the serving then the default portion), per
  100 ml over its ml, and by servings with neither, never by an invented weight or millilitres taken
  for grams. A label is consistent when no part (saturated, trans, mono- and polyunsaturated fat;
  sugars, starch, polyols; added sugars; fibre under `us` and `ca` rules) is more than the whole
  that includes it, and values over 900 kcal or 100 g of macronutrients per 100 g or 100 ml are
  implausible. `label-vectors.json` holds 14 worked labels. A label read by a model lists what it
  read in `provenance.generated` until the person has checked it, then names the label as its
  source and lists nothing.
- The API core's `createFood` takes `gtin` (one code), `brand`, `label` and `nutrients_per_100ml`,
  and refuses a label with a part over its whole; `getFood` answers a `gtin:` ID with the user's own
  food first and still reads one they deleted, as `status: "deprecated"`. The MCP profile's core
  adds `create_food`, which an assistant calls only after the person confirms the numbers.
- The reference server's extensions (the `lifterclub` part of the MCP profile, and the A2A
  card's extension skills) add `read_food_label` and `read-food-label`: a photo of a nutrition
  label read into a draft for `create_food`, every number checked against the label, nothing saved.
- Targets documents in the API core give `ofl_version` as any `0.x` rather than the constant
  `"0.2"`, so a server writing a newer minor version still matches.
- Changed: the API core's `FoodMatch` (search results) may be `kind: branded`, a packaged product
  named by its `gtin:` ID, with its `brand` and, for a drink, `nutrients_per_100ml`; a product
  scores at most 0.8, or 0.85 when the query names its brand, so words alone never match it surely.

- Changed: a catalogue may host `kind: branded` foods from a source whose licence allows copying
  (CC0, such as USDA FoodData Central's Global Branded Food Products Database) and still name them
  `gtin:`, with `provenance.sources` naming the source and release, its record ID, licence and
  date (section 3). Products from a share-alike source (Open Food Facts, ODbL) are still looked
  up, never copied. When two sources answer for one GTIN, the hosting system picks an order,
  answers with the first and names that source; readers don't merge them. Wording only: no schema
  changes.

- Fixed: the specification still read as v0.1 in places. Its status is v0.2; section 2 lists
  `saved-meal.json`, section 3 the `saved:` namespace (and `example:`, for documentation, which
  never names a real record), section 11 every core tool (recipes, saved meals, `log_meal_again`,
  targets and the nutrition summary) and the reference server's extensions, and section 14 no
  longer calls saved meals out of scope. The MCP profile README lists the same tools, with
  `log_meal_photo` and `import_recipe`.
- Fixed: the examples and vectors named `ofc:` foods the Open Food Catalogue doesn't have
  (`ofc:oats-dry`, `ofc:banana-raw`) or has with other names, portions and densities
  (`ofc:milk-whole`, `ofc:egg-whole-raw`). They're now `example:oats-dry`, `example:banana-raw`,
  `example:milk-whole` and `example:egg-whole-raw`, illustrative and fixed; every number is
  unchanged. Water in section 7 and the `water_g` note name a real catalogue food, `ofc:water-tap`.
- Fixed: `examples/log.json` is v0.2, holds `saved_meals` and `deleted_meals`, and was exported
  after the meals it holds.
- The README no longer links a research note that isn't published.

- The API core answers a barcode that can't be looked up just now with `barcode_unavailable` (503,
  `Retry-After`), the code the MCP profile and the A2A agent already used, where it said
  `internal_error`. Every surface of the reference server now takes its codes from one mapping.

## v0.2 draft, 2026-11-13

Saved meals, and the API core and MCP profile for recipes, saved meals and logging a meal again.
Only additions: every v0.1 document stays valid.

- **v0.2: saved meals.** `saved-meal.json` is a meal a person keeps to log again: a `name` and
  items shaped like meal items, with an optional `meal_type`, `label` and `notes`. Logging one makes
  a new meal whose items are counted again from their foods (section 8); an estimated amount stays
  estimated. A log holds them in `saved_meals`. Logging a meal again works the same way.
- The API core has recipes (`/v1/recipes`), saved meals (`/v1/saved-meals`, `.../log`) and
  `POST /v1/meals/{id}/copy`; the MCP profile's core adds `save_recipe`, `get_recipes`,
  `delete_recipe`, `save_meal`, `get_saved_meals`, `delete_saved_meal` and `log_meal_again`.
- The API core holds Open Food Log alone: the exercise candidates on a problem, the workout and
  sentence-parser error codes and their warnings, and the reference server's limits and extras in
  the prose are gone. A problem's `code` is one of `invalid_input`, `consent_required`,
  `not_found`, `undo_unavailable`, `rate_limited`, `idempotency_conflict`, `unauthenticated`,
  `internal_error` and `barcode_unavailable`; a server may send more, which a client treats as the closest of these.
- The API core (`api/core.yaml`): the REST routes any Open Food Log server serves over a person's
  food log (foods, meals and their change feed, targets and the nutrition summary, the export and webhooks, whose meal events are
  signed in `OFL-Signature`), generated from the reference server. A meal's `external_id` replays
  for the app that sent it, and one the person deleted stays deleted.
- `ofl conformance <base-url>` and `ofl conformance mcp <mcp-url>` check a server against the core
  and the MCP profile as one test person; `ofl vectors` checks an amount calculation against the
  amount vectors (package `conformance`). The reference server runs all three in its tests.
- A Go client for the core (`clients/go`); the TypeScript one is `@openexercise/open-workout-client/openfoodlog`.
- Catalogue: 1,283 liquids gain `density_g_per_ml`, so an amount in ml, l or fl oz can be weighed
  (whole milk is 1.0313 g/ml). Each comes from FoodData Central: a measured specific gravity, or the
  weight of one of the food's own volume portions over its volume, named in `provenance.sources`.
  Liquids with no volume portion, or one outside any liquid's density, have none; `catalogue/REPORT.md`
  lists them. The schemas are unchanged.

## Catalogue v0.6.0, 2026-11-12

The catalogue fills OFL v0.1. Every food keeps its `ofc:` ID, name, aliases, portions and density,
and every value it had is unchanged; nothing is removed.

- **Nutrients:** every one of the 52 keys that FoodData Central gives for a food, read by its number in
  `nutrients.json`: the B vitamins (folate as DFE, folic acid apart), vitamins E and K, phosphorus,
  copper, manganese, selenium, iodine, molybdenum, choline, ALA, EPA, DHA and starch. Folate DFE is
  on 11,298 foods, vitamin K on 9,859, choline on 9,502. A key FoodData Central doesn't give stays
  absent: added sugars, polyols, chromium and chloride aren't in these downloads at all.
- **Worked out by section 4 only:** `energy_kj` (kcal × 4.184) where FoodData Central gives no kJ,
  `salt_g` (sodium × 2.5) and `carbohydrate_available_g` (carbohydrate − fibre), each named in the
  record's `provenance.sources`.
- **Category:** FoodData Central's food category, or a survey food's WWEIA category, on all 12,442
  foods, scheme `fdc`, basis `inferred`. No allergens, diet flags or glycemic values: no CC0 source in
  hand states them.
- `catalogue/REPORT.md` counts every key per source and says why each missing one is missing. The
  FoodData Central releases are the same as v0.3.0's, retrieved again on 2026-11-12. The schemas are
  unchanged.

## v0.1 draft, 2026-11-12

A complete schema: everything here is optional and additive, so every v0 document stays valid.

- **Versions and extensions:** `ofl_version` on every document; minor versions only add (section 13);
  extensions are named `x-<vendor>-…`, with a registry in the README. Nutrient `x-` keys may now
  contain hyphens, for the vendor prefix.
- **Nutrients:** 24 keys to 52: `energy_kj`, ALA, EPA and DHA, `carbohydrate_available_g` (the EU
  basis, without fibre), starch, polyols, `salt_g`, phosphorus, copper, manganese, selenium, iodine,
  chromium, molybdenum, chloride, vitamins E and K, the B vitamins (folate as DFE, folic acid apart),
  choline. Mappings checked against each source again: added sugars gain INFOODS `SUGAD` and FDC
  539; vitamin A gains `VITA_RAE`; alcohol stays unmapped in Health Connect and HealthKit, which
  have no grams of ethanol (now said in its notes). **Correction:** `water_g` no longer maps to
  HealthKit's `dietaryWater`, which is water drunk by volume. Net carbs and IU conversions are
  defined in section 4, never stored.
- **Foods:** `nutrients_basis` (`100g`, `100ml`, `serving`) with `nutrients_per_100ml`; `label`
  (region, declared serving, servings per container, per-serving values, %DV); `category`,
  `allergens` (the EU 14 and US 9, `contains` or `may_contain`), `diet_flags`, `ingredients_text`,
  `glycemic_index` and `glycemic_load`, each `declared` or `inferred`; `kind: supplement` and
  `identifiers.dsld_id`.
- **Amounts:** the `serving` unit, an item's `share`, and amounts counted by volume or serving when a
  food can't be weighed; new codes `serving_unknown` and `serving_weight_unknown` (section 6). Eight
  new amount vectors.
- **Meals:** `timezone` (IANA), `logged_at`, a free `label`, `recorded_by`, `media` references, and
  per-item `share` and `confidence`. Hydration is `water_g`; plain water is an item.
- **Recipes** (`recipe.json`, section 8): lines shaped like meal items, `servings`, `yield_g` or a
  `cooking_yield_factor`; `recipe:` IDs; `recipe-vectors.json`.
- **Targets** (`targets.json`, section 9): `min`, `max` or `target` per day or meal, by weekday, from
  `effective_from`, `set_by`; met, under, above or unknown; `target-vectors.json`.
- **Log:** `recipes` and `targets`.
- **Not in v0:** body metrics, glucose and fasting windows are out of scope, pointing to Health
  Connect, HealthKit and FHIR.
- Examples: a packaged food with its label and attributes, a supplement, a dinner with a shared dish,
  a drink and a recipe, the recipe, targets, and the log holding them.

## Catalogue v0.3.0, 2026-11-10

- 1,283 liquids gain `density_g_per_ml`, so an amount in ml, l or fl oz can be weighed (whole milk is
  1.0313 g/ml). Each comes from FoodData Central: a measured specific gravity, or the weight of one of
  the food's own volume portions over its volume, named in `provenance.sources`. Liquids with no
  volume portion, or one outside any liquid's density, have none; `catalogue/REPORT.md` lists them.
  The schemas are unchanged.

## v0 draft, MCP tool profile, 2026-11-09

The MCP tool profile (`mcp/tools.json`), generated from the reference server: the core `log_meal`,
`get_meals`, `update_meal`, `delete_meal`, `search_foods` and `undo`, marked
`dev.openfoodlog/profile`, with the reference server's `log_meal_text` and `lookup_barcode` as
extensions. Section 9 points at it.

## v0 draft, 2026-11-09

First draft: the food, meal and log schemas, the nutrient vocabulary (24 keys mapped to INFOODS,
FoodData Central, Health Connect and HealthKit), amount vectors, examples, and the specification.
