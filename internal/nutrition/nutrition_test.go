package nutrition

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/fee1good/korzina/internal/catalog"
)

const (
	normsPath     = "../../data/norms.yaml"
	nutrientsPath = "../../data/nutrients.csv"
	catalogPath   = "../../data/catalog.json"
)

func loadNorms(t *testing.T) *Norms {
	t.Helper()
	n, err := LoadNorms(normsPath)
	if err != nil {
		t.Fatalf("load norms: %v", err)
	}
	return n
}

func loadFoods(t *testing.T) Foods {
	t.Helper()
	f, err := LoadFoods(nutrientsPath)
	if err != nil {
		t.Fatalf("load foods: %v", err)
	}
	return f
}

func assertVector(t *testing.T, got, want Vector) {
	t.Helper()
	for n := range NumNutrients {
		if math.Abs(got[n]-want[n]) > 1e-9 {
			t.Errorf("%s = %v, want %v", n, got[n], want[n])
		}
	}
}

func TestFamilyNormWomanBoyGirl(t *testing.T) {
	norms := loadNorms(t)
	got, err := norms.FamilyNorm([]Member{
		{Sex: Female, Age: 30},
		{Sex: Male, Age: 9},
		{Sex: Female, Age: 5},
	})
	if err != nil {
		t.Fatalf("family norm: %v", err)
	}
	woman := Vector{1800, 63, 60, 252, 20, 100, 800, 1.5, 1.8, 400, 1000, 18, 420}
	boy := Vector{2100, 63, 70, 305, 16, 60, 700, 1.1, 1.2, 200, 1100, 12, 250}
	girl := Vector{1800, 54, 60, 261, 12, 50, 500, 0.9, 1.0, 200, 900, 10, 200}
	want := Vector{
		Kcal: 39900, Protein: 1260, Fat: 1330, Carbs: 5726, Fiber: 336,
		VitC: 1470, VitA: 14000, B1: 24.5, B2: 28, Folate: 5600,
		Ca: 21000, Fe: 280, Mg: 6090,
	}
	assertVector(t, got, want)
	assertVector(t, woman.Add(boy).Add(girl).Scale(7), want)
}

func TestDaily(t *testing.T) {
	norms := loadNorms(t)
	tests := []struct {
		name   string
		member Member
		want   Vector
	}{
		{
			name:   "man 18 default activity",
			member: Member{Sex: Male, Age: 18},
			want:   Vector{2400, 84, 80, 336, 20, 100, 900, 1.5, 1.8, 400, 1000, 10, 420},
		},
		{
			name:   "woman 64 activity 3",
			member: Member{Sex: Female, Age: 64, Activity: 3},
			want:   Vector{2300, 72, 77, 331, 20, 100, 800, 1.5, 1.8, 400, 1000, 18, 420},
		},
		{
			name:   "man 44 activity 4",
			member: Member{Sex: Male, Age: 44, Activity: 4},
			want:   Vector{3650, 110, 122, 529, 20, 100, 900, 1.5, 1.8, 400, 1000, 10, 420},
		},
		{
			name:   "man 65 elderly ignores activity",
			member: Member{Sex: Male, Age: 65, Activity: 4},
			want:   Vector{2400, 84, 80, 336, 20, 100, 900, 1.5, 1.8, 400, 1200, 10, 420},
		},
		{
			name:   "woman 80 elderly",
			member: Member{Sex: Female, Age: 80},
			want:   Vector{1800, 63, 60, 252, 20, 100, 800, 1.5, 1.8, 400, 1200, 18, 420},
		},
		{
			name:   "child 1",
			member: Member{Sex: Male, Age: 1},
			want:   Vector{1300, 39, 44, 188, 10, 45, 450, 0.8, 0.9, 100, 800, 10, 80},
		},
		{
			name:   "girl 11",
			member: Member{Sex: Female, Age: 11},
			want:   Vector{2300, 69, 77, 334, 20, 60, 800, 1.3, 1.5, 300, 1200, 15, 300},
		},
		{
			name:   "boy 14",
			member: Member{Sex: Male, Age: 14},
			want:   Vector{2500, 75, 83, 363, 20, 70, 1000, 1.3, 1.5, 300, 1200, 12, 300},
		},
		{
			name:   "boy 17",
			member: Member{Sex: Male, Age: 17},
			want:   Vector{2900, 87, 97, 421, 22, 90, 1000, 1.5, 1.8, 400, 1200, 15, 400},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := norms.Daily(tt.member)
			if err != nil {
				t.Fatalf("daily: %v", err)
			}
			assertVector(t, got, tt.want)
		})
	}
}

func TestDailyRejectsInvalidMember(t *testing.T) {
	norms := loadNorms(t)
	tests := []struct {
		name   string
		member Member
	}{
		{"age zero", Member{Sex: Female, Age: 0}},
		{"negative age", Member{Sex: Male, Age: -3}},
		{"unknown sex", Member{Sex: "x", Age: 30}},
		{"unknown activity", Member{Sex: Male, Age: 30, Activity: 7}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := norms.Daily(tt.member)
			if !errors.Is(err, ErrInvalidMember) {
				t.Fatalf("err = %v, want ErrInvalidMember", err)
			}
		})
	}
}

func TestFamilyNormReportsEveryBadMember(t *testing.T) {
	norms := loadNorms(t)
	_, err := norms.FamilyNorm([]Member{
		{Sex: Female, Age: 30},
		{Sex: Male, Age: 0},
		{Sex: "x", Age: 5},
	})
	if !errors.Is(err, ErrInvalidMember) {
		t.Fatalf("err = %v, want ErrInvalidMember", err)
	}
	for _, part := range []string{"member 1", "member 2"} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not mention %q", err, part)
		}
	}
}

func TestDefaultActivityGroup(t *testing.T) {
	norms := loadNorms(t)
	if norms.DefaultActivity != 1 {
		t.Fatalf("default activity = %d, want 1", norms.DefaultActivity)
	}
	def, err := norms.Daily(Member{Sex: Female, Age: 30})
	if err != nil {
		t.Fatal(err)
	}
	explicit, err := norms.Daily(Member{Sex: Female, Age: 30, Activity: 1})
	if err != nil {
		t.Fatal(err)
	}
	assertVector(t, def, explicit)
}

func TestEveryCatalogCategoryHasNutrients(t *testing.T) {
	foods := loadFoods(t)
	c, err := catalog.FileSource{Path: catalogPath}.Load(t.Context())
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	seen := map[string]bool{}
	for _, it := range c.Items {
		if seen[it.Category] {
			continue
		}
		seen[it.Category] = true
		if _, ok := foods[it.Category]; !ok {
			t.Errorf("category %q is missing in nutrients.csv", it.Category)
		}
	}
	if len(seen) == 0 {
		t.Fatal("catalog has no categories")
	}
}

func TestLoadFoods(t *testing.T) {
	foods := loadFoods(t)
	if len(foods) != 47 {
		t.Errorf("foods = %d, want 47", len(foods))
	}
	eggs, ok := foods["eggs"]
	if !ok {
		t.Fatal("eggs missing")
	}
	if eggs.EdibleShare != 0.88 || eggs.PieceG != 55 {
		t.Errorf("eggs share/piece = %v/%v, want 0.88/55",
			eggs.EdibleShare, eggs.PieceG)
	}
	got := eggs.Nutrients(eggs.PieceG * 10)
	if want := 143.0 * 550 * 0.88 / 100; math.Abs(got[Kcal]-want) > 1e-9 {
		t.Errorf("10 eggs kcal = %v, want %v", got[Kcal], want)
	}
	if want := 12.56 * 550 * 0.88 / 100; math.Abs(got[Protein]-want) > 1e-9 {
		t.Errorf("10 eggs protein = %v, want %v", got[Protein], want)
	}
	mince := foods["minced_meat"]
	if len(mince.FDCIDs) != 2 {
		t.Errorf("minced meat fdc ids = %v, want 2 ids", mince.FDCIDs)
	}
	if foods["tea"].Per100g != (Vector{}) {
		t.Errorf("tea nutrients = %v, want zero", foods["tea"].Per100g)
	}
}

const foodsHeader = "category,fdc_ids,usda_description,edible_share,piece_g," +
	"kcal,protein_g,fat_g,carbs_g,fiber_g,vit_c_mg,vit_a_ug,b1_mg,b2_mg," +
	"folate_ug,ca_mg,fe_mg,mg_mg,note\n"

func TestParseFoodsRejectsBadRows(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"zero edible share", "rice,1,r,0,,1,1,1,1,1,1,1,1,1,1,1,1,1,\n"},
		{"share above one", "rice,1,r,1.2,,1,1,1,1,1,1,1,1,1,1,1,1,1,\n"},
		{"negative nutrient", "rice,1,r,1,,-1,1,1,1,1,1,1,1,1,1,1,1,1,\n"},
		{"nan nutrient", "rice,1,r,1,,NaN,1,1,1,1,1,1,1,1,1,1,1,1,\n"},
		{"bad piece", "rice,1,r,1,0,1,1,1,1,1,1,1,1,1,1,1,1,1,\n"},
		{"empty category", ",1,r,1,,1,1,1,1,1,1,1,1,1,1,1,1,1,\n"},
		{"duplicate", "rice,1,r,1,,1,1,1,1,1,1,1,1,1,1,1,1,1,\n" +
			"rice,1,r,1,,1,1,1,1,1,1,1,1,1,1,1,1,1,\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseFoods(strings.NewReader(foodsHeader + tt.body))
			if !errors.Is(err, ErrInvalidFood) {
				t.Fatalf("err = %v, want ErrInvalidFood", err)
			}
		})
	}
}

func TestParseFoodsRequiresColumns(t *testing.T) {
	header := strings.Replace(foodsHeader, ",fe_mg", "", 1)
	_, err := ParseFoods(strings.NewReader(header))
	if err == nil || !strings.Contains(err.Error(), `"fe_mg"`) {
		t.Fatalf("err = %v, want missing fe_mg column", err)
	}
}

const validNorms = `
nutrients: [kcal, protein_g, fat_g, carbs_g, fiber_g, vit_c_mg, vit_a_ug, b1_mg, b2_mg, folate_ug, ca_mg, fe_mg, mg_mg]
default_activity_group: 1
adults:
  activity_groups:
    1: {kfa: 1.4}
  age_bands: ["18-64"]
  elderly_bands: ["65+"]
  macro:
    m:
      kcal: {1: [2000], elderly: [1900]}
      protein_g: {1: [80], elderly: [70]}
      fat_g: {1: [70], elderly: [60]}
      carbs_g: {1: [300], elderly: [280]}
    f:
      kcal: {1: [1800], elderly: [1700]}
      protein_g: {1: [60], elderly: [55]}
      fat_g: {1: [60], elderly: [55]}
      carbs_g: {1: [250], elderly: [240]}
  micro:
    m: {fiber_g: 20, vit_c_mg: 100, vit_a_ug: 900, b1_mg: 1.5, b2_mg: 1.8, folate_ug: 400, ca_mg: 1000, fe_mg: 10, mg_mg: 420}
    f: {fiber_g: 20, vit_c_mg: 100, vit_a_ug: 800, b1_mg: 1.5, b2_mg: 1.8, folate_ug: 400, ca_mg: 1000, fe_mg: 18, mg_mg: 420}
  ca_mg_over_65: 1200
children:
  - {ages: "1-17", sex: any, kcal: 1300, protein_g: 39, fat_g: 44, carbs_g: 188, fiber_g: 10, vit_c_mg: 45, vit_a_ug: 450, b1_mg: 0.8, b2_mg: 0.9, folate_ug: 100, ca_mg: 800, fe_mg: 10, mg_mg: 80}
`

func TestParseNormsMinimal(t *testing.T) {
	n, err := ParseNorms([]byte(validNorms))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	got, err := n.Daily(Member{Sex: Male, Age: 90})
	if err != nil {
		t.Fatal(err)
	}
	assertVector(t, got,
		Vector{1900, 70, 60, 280, 20, 100, 900, 1.5, 1.8, 400, 1200, 10, 420})
}

func TestDailyChildAgeGap(t *testing.T) {
	data := strings.Replace(validNorms, `ages: "1-17"`, `ages: "1-6"`, 1)
	n, err := ParseNorms([]byte(data))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, err := n.Daily(Member{Sex: Female, Age: 10}); !errors.Is(err, ErrInvalidMember) {
		t.Errorf("err = %v, want ErrInvalidMember", err)
	}
}

func TestParseNormsRejectsBrokenFile(t *testing.T) {
	tests := []struct {
		name, old, new string
	}{
		{"nutrient order", "fat_g, carbs_g, fiber_g", "carbs_g, fat_g, fiber_g"},
		{"short macro series", "kcal: {1: [2000]", "kcal: {1: []"},
		{"missing micro", "fe_mg: 18, ", ""},
		{"unknown default group", "default_activity_group: 1",
			"default_activity_group: 2"},
		{"band gap", `elderly_bands: ["65+"]`, `elderly_bands: ["66+"]`},
		{"child unknown field", "mg_mg: 80}", "mg_mg: 80, zinc_mg: 3}"},
		{"child bad sex", "sex: any", "sex: x"},
		{"zero ca over 65", "ca_mg_over_65: 1200", "ca_mg_over_65: 0"},
		{"adult bands end early", `age_bands: ["18-64"]`, `age_bands: ["18-60"]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := strings.Replace(validNorms, tt.old, tt.new, 1)
			if data == validNorms {
				t.Fatalf("replacement %q not applied", tt.old)
			}
			_, err := ParseNorms([]byte(data))
			if !errors.Is(err, ErrInvalidNorms) {
				t.Fatalf("err = %v, want ErrInvalidNorms", err)
			}
		})
	}
}

func TestAgeGroups(t *testing.T) {
	n := loadNorms(t)
	got := n.AgeGroups()
	want := []AgeGroup{
		{From: 1, To: 2, Child: true},
		{From: 3, To: 6, Child: true},
		{From: 7, To: 10, Child: true},
		{From: 11, To: 14, Child: true, BySex: true},
		{From: 15, To: 17, Child: true, BySex: true},
		{From: 18, To: 29},
		{From: 30, To: 44},
		{From: 45, To: 64},
		{From: 65, To: 74},
		{From: 75, To: math.MaxInt},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("AgeGroups() = %v, want %v", got, want)
	}
	if !got[len(got)-1].Open() || got[0].Open() {
		t.Error("only the last group must be open")
	}
	for _, g := range got {
		for _, sex := range []Sex{Male, Female} {
			if _, err := n.Daily(Member{Sex: sex, Age: g.From}); err != nil {
				t.Errorf("group %v: %v", g, err)
			}
		}
	}
}
