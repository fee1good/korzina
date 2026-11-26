import csv
import pathlib
import sys

SR = pathlib.Path(sys.argv[1])
OUT = pathlib.Path(sys.argv[2])

NUTRIENTS = {
    "kcal": "1008",
    "protein_g": "1003",
    "fat_g": "1004",
    "carbs_g": "1005",
    "fiber_g": "1079",
    "vit_c_mg": "1162",
    "vit_a_ug": "1106",
    "b1_mg": "1165",
    "b2_mg": "1166",
    "folate_ug": "1190",
    "ca_mg": "1087",
    "fe_mg": "1089",
    "mg_mg": "1090",
}
FOLATE_TOTAL = "1177"

ZERO = "zero"

CATEGORIES = [
    ("buckwheat", [(170685, 1.0)], 1.0, None, ""),
    ("rice", [(168931, 1.0)], 1.0, None, ""),
    ("millet", [(169702, 1.0)], 1.0, None, ""),
    ("oat_flakes", [(173904, 1.0)], 1.0, None, ""),
    ("pearl_barley", [(170284, 1.0)], 1.0, None, ""),
    ("peas", [(172428, 1.0)], 1.0, None, ""),
    ("beans", [(173744, 1.0)], 1.0, None, ""),
    ("lentils", [(172420, 1.0)], 1.0, None, ""),
    ("pasta", [(168927, 1.0)], 1.0, None, "unenriched"),
    ("flour", [(169761, 1.0)], 1.0, None, "unenriched"),
    ("eggs", [(171287, 1.0)], 0.88, 55, "shell 12%"),
    ("chicken_whole", [(171447, 1.0)], 0.70, None, "bones"),
    ("chicken_legs", [(172378, 1.0)], 0.75, None, "bones"),
    ("chicken_liver", [(171060, 1.0)], 1.0, None, ""),
    ("minced_meat", [(167902, 0.5), (174036, 0.5)], 1.0, None,
     "pork and beef 80/20 average"),
    ("pollock", [(173725, 1.0)], 0.72, None, "glaze, bones, skin"),
    ("hake", [(173713, 1.0)], 0.73, None, "whiting as proxy"),
    ("herring", [(175116, 1.0)], 0.60, None, "head, guts, bones"),
    ("canned_fish", [(175121, 1.0)], 0.80, None, "drained solids"),
    ("saury", [(175139, 1.0)], 0.80, None, "sardine in oil as proxy"),
    ("milk", [(171265, 1.0)], 1.0, None, "whole milk, no added vitamin A"),
    ("kefir", [(171265, 1.0)], 1.0, None,
     "whole milk as proxy: SR kefir is vitamin A fortified"),
    ("cottage_cheese", [(172179, 1.0)], 1.0, None,
     "creamed cottage cheese, protein lower than Russian tvorog"),
    ("sour_cream", [(171256, 1.0)], 1.0, None, "reduced fat"),
    ("cheese", [(171241, 1.0)], 1.0, None, "gouda"),
    ("butter", [(173430, 1.0)], 1.0, None, ""),
    ("sunflower_oil", [(171025, 1.0)], 1.0, None, ""),
    ("potato", [(170026, 1.0)], 0.70, None, "peel, Nov-Dec"),
    ("cabbage", [(169975, 1.0)], 0.80, None, ""),
    ("carrot", [(170393, 1.0)], 0.80, None, ""),
    ("beet", [(169145, 1.0)], 0.80, None, ""),
    ("onion", [(170000, 1.0)], 0.84, None, ""),
    ("garlic", [(169230, 1.0)], 0.78, None, ""),
    ("cucumber", [(168409, 1.0)], 0.95, None, ""),
    ("tomato", [(170457, 1.0)], 0.95, None, ""),
    ("apple", [(171688, 1.0)], 0.88, None, "core"),
    ("banana", [(173944, 1.0)], 0.60, None, "peel"),
    ("orange", [(169097, 1.0)], 0.70, None, "peel"),
    ("frozen_veg", [(170471, 1.0)], 1.0, None, ""),
    ("green_peas", [(170015, 1.0)], 0.60, None, "drained solids"),
    ("corn", [(169214, 1.0)], 0.65, None, "drained solids"),
    ("tomato_paste", [(170459, 1.0)], 1.0, None, ""),
    ("bread_rye", [(168886, 0.62)], 1.0, None,
     "computed: 62 g medium rye flour per 100 g bread"),
    ("loaf", [(169761, 0.70)], 1.0, None,
     "computed: 70 g unenriched wheat flour per 100 g bread"),
    ("sugar", [(169655, 1.0)], 1.0, None, ""),
    ("salt", [(173468, 1.0)], 1.0, None, ""),
    ("tea", ZERO, 1.0, None, "negligible nutrients per serving"),
]


def load():
    desc = {}
    with open(SR / "food.csv") as f:
        for r in csv.DictReader(f):
            desc[r["fdc_id"]] = r["description"]
    wanted = {str(i) for _, src, *_ in CATEGORIES if src != ZERO
              for i, _ in src}
    ids = set(NUTRIENTS.values()) | {FOLATE_TOTAL}
    amounts = {}
    with open(SR / "food_nutrient.csv") as f:
        for r in csv.DictReader(f):
            if r["fdc_id"] in wanted and r["nutrient_id"] in ids:
                amounts[(r["fdc_id"], r["nutrient_id"])] = float(r["amount"])
    return desc, amounts


def value(amounts, fdc, nid):
    v = amounts.get((fdc, nid))
    if v is None and nid == NUTRIENTS["folate_ug"]:
        v = amounts.get((fdc, FOLATE_TOTAL))
    return v if v is not None else 0.0


def main():
    desc, amounts = load()
    cols = ["category", "fdc_ids", "usda_description", "edible_share",
            "piece_g", *NUTRIENTS, "note"]
    with open(OUT, "w", newline="") as f:
        w = csv.DictWriter(f, fieldnames=cols)
        w.writeheader()
        for cat, src, edible, piece, note in CATEGORIES:
            row = {"category": cat, "edible_share": edible,
                   "piece_g": piece or "", "note": note}
            if src == ZERO:
                row.update({k: 0 for k in NUTRIENTS})
                row.update({"fdc_ids": "", "usda_description": ""})
            else:
                for k, nid in NUTRIENTS.items():
                    row[k] = round(sum(value(amounts, str(i), nid) * share
                                       for i, share in src), 3)
                row["fdc_ids"] = " ".join(str(i) for i, _ in src)
                row["usda_description"] = " + ".join(
                    f"{share:g} x {desc[str(i)]}" if share != 1.0
                    else desc[str(i)] for i, share in src)
            w.writerow(row)


if __name__ == "__main__":
    main()
