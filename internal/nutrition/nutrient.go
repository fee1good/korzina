package nutrition

import "fmt"

type Nutrient int

const (
	Kcal Nutrient = iota
	Protein
	Fat
	Carbs
	Fiber
	VitC
	VitA
	B1
	B2
	Folate
	Ca
	Fe
	Mg
	NumNutrients
)

var nutrientKeys = [NumNutrients]string{
	Kcal:    "kcal",
	Protein: "protein_g",
	Fat:     "fat_g",
	Carbs:   "carbs_g",
	Fiber:   "fiber_g",
	VitC:    "vit_c_mg",
	VitA:    "vit_a_ug",
	B1:      "b1_mg",
	B2:      "b2_mg",
	Folate:  "folate_ug",
	Ca:      "ca_mg",
	Fe:      "fe_mg",
	Mg:      "mg_mg",
}

var macroNutrients = []Nutrient{Kcal, Protein, Fat, Carbs}

var microNutrients = []Nutrient{Fiber, VitC, VitA, B1, B2, Folate, Ca, Fe, Mg}

func (n Nutrient) Key() string {
	if n < 0 || n >= NumNutrients {
		return fmt.Sprintf("nutrient(%d)", int(n))
	}
	return nutrientKeys[n]
}

func (n Nutrient) String() string {
	return n.Key()
}

func NutrientByKey(key string) (Nutrient, bool) {
	for n := range NumNutrients {
		if nutrientKeys[n] == key {
			return n, true
		}
	}
	return 0, false
}

type Vector [NumNutrients]float64

func (v Vector) Add(w Vector) Vector {
	for n := range NumNutrients {
		v[n] += w[n]
	}
	return v
}

func (v Vector) Scale(k float64) Vector {
	for n := range NumNutrients {
		v[n] *= k
	}
	return v
}
