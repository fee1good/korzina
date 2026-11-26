import csv
import json
import pathlib
import re
import sys
from collections import defaultdict

ROOT = pathlib.Path(__file__).parent
RAW = ROOT / "raw"
CAP = 1.3
PER_CATEGORY = 3
CAPTURED_AT = "2026-11-26"
ROSSTAT_PERIOD = "2026-10"

ROSSTAT = {
    "buckwheat": "Крупа гречневая-ядрица",
    "rice": "Рис шлифованный",
    "millet": "Пшено",
    "oat_flakes": "Овсяные хлопья",
    "pearl_barley": "Крупы овсяная и перловая",
    "peas": "Горох и фасоль",
    "beans": "Горох и фасоль",
    "lentils": "Горох и фасоль",
    "pasta": "Макаронные изделия из пшеничной муки высшего сорта",
    "flour": "Мука пшеничная",
    "eggs": "Яйца куриные",
    "chicken_whole": "Куры охлажденные и мороженые",
    "chicken_legs": "Окорочка куриные",
    "chicken_liver": "Печень птицы",
    "minced_meat": "Фарш мясной",
    "pollock": "Рыба мороженая разделанная (кроме лососевых пород)",
    "hake": "Рыба мороженая разделанная (кроме лососевых пород)",
    "herring": "Сельдь соленая",
    "canned_fish": "Консервы рыбные натуральные и с добавлением масла",
    "saury": "Консервы рыбные натуральные и с добавлением масла",
    "milk": "Молоко питьевое цельное пастеризованное 2,5-3,2% жирности",
    "kefir": "Кефир",
    "cottage_cheese": "Творог",
    "sour_cream": "Сметана",
    "cheese": "Сыры твердые",
    "butter": "Масло сливочное",
    "sunflower_oil": "Масло подсолнечное",
    "potato": "Картофель",
    "cabbage": "Капуста белокочанная свежая",
    "carrot": "Морковь",
    "beet": "Свёкла столовая",
    "onion": "Лук репчатый",
    "garlic": "Чеснок",
    "cucumber": "Огурцы свежие",
    "tomato": "Помидоры свежие",
    "apple": "Яблоки",
    "banana": "Бананы",
    "orange": "Апельсины",
    "frozen_veg": "Овощи замороженные",
    "green_peas": "Горошек зеленый консервированный",
    "corn": "Овощи натуральные консервированные",
    "tomato_paste": "Консервы томатные",
    "bread_rye": "Хлеб из ржаной муки",
    "loaf": "Хлеб и булочные изделия из пшеничной муки",
    "sugar": "Сахар-песок",
    "salt": "Соль поваренная пищевая",
    "tea": "Чай черный байховый, кг",
}


LIQUIDS = {"milk", "kefir", "sunflower_oil"}

JUNK = re.compile(
    r"посудомоеч|finish|тёрт|терт|измельч|жгуч|протёрт|протерт|"
    r"резан|соломк|с чесноком|с зеленью|приправ|айдахо|бэби|черри|"
    r"корнишон|хрустик|черника|клубник|ваниль|шоколад|с травами|рататуй|"
    r"по-деревенски|малосол|замороженн.*фасол|фасол.*замороженн",
    re.I,
)

NAME_TAIL = re.compile(r",?\s*(цена за 1 кг|1 кг)\s*$", re.I)


def norm_name(title):
    return NAME_TAIL.sub("", title).strip().lower()


def num(x):
    try:
        return float(x)
    except (TypeError, ValueError):
        return None


def load_rosstat():
    out = {}
    with open(RAW / "rosstat_10-2026_rf_msk.csv") as f:
        for r in csv.DictReader(f):
            out[r["name"]] = (num(r["msk_rub"]), num(r["rf_rub"]))
    return out


def rosstat_price(table, prefix):
    for name, (msk, rf) in table.items():
        if name.startswith(prefix):
            return msk or rf, name
    raise KeyError(prefix)


def unit_size(row, category):
    if category == "eggs":
        pcs = int(row["pack_pcs"] or 10)
        return pcs / 10, "10 шт"
    g = num(row["pack_g_or_ml"])
    if not g:
        return None, None
    return g / 1000, "л" if category in LIQUIDS else "кг"


def main():
    ros = load_rosstat()
    with open(RAW / "5ka_basket_candidates.csv") as f:
        rows = list(csv.DictReader(f))

    seen = set()
    by_cat = defaultdict(list)
    for r in rows:
        cat = r["category"]
        key = (cat, norm_name(r["title"]))
        if key in seen or JUNK.search(r["title"]):
            continue
        size, unit = unit_size(r, cat)
        hi, lo = num(r["price_max_rub"]), num(r["price_min_rub"])
        if not size or hi is None:
            continue
        ref, ref_name = rosstat_price(ros, ROSSTAT[cat])
        per_unit_hi = hi / size
        per_unit = min(per_unit_hi, ref * CAP) if ref else per_unit_hi
        seen.add(key)
        by_cat[cat].append({
            "id": r["uuid"],
            "category": cat,
            "name": r["title"],
            "pack_size": round(size * (10 if cat == "eggs" else 1000), 1),
            "pack_unit": ("шт" if cat == "eggs"
                          else "мл" if cat in LIQUIDS else "г"),
            "price_rub": round(per_unit * size, 2),
            "price_per_unit_rub": round(per_unit, 2),
            "price_unit": unit,
            "capped": per_unit < per_unit_hi,
            "price_5ka_max_per_unit_rub": round(per_unit_hi, 2),
            "price_5ka_min_rub": lo,
            "price_5ka_max_rub": hi,
            "rosstat_msk_per_unit_rub": ref,
            "rosstat_item": ref_name,
        })

    items = []
    for cat in ROSSTAT:
        cands = sorted(by_cat.get(cat, []),
                       key=lambda x: (x["price_5ka_max_per_unit_rub"],
                                      -x["pack_size"]))
        if not cands:
            print(f"no items for {cat}", file=sys.stderr)
        items.extend(cands[:PER_CATEGORY])

    catalog = {
        "meta": {
            "store": "Пятёрочка, Москва",
            "source": "edadeal.ru (зеркало каталога 5ka.ru)",
            "captured_at": CAPTURED_AT,
            "price_rule": (
                f"верхняя цена по магазинам Москвы, но не выше "
                f"средней цены Росстата по Москве × {CAP}"
            ),
            "rosstat_period": ROSSTAT_PERIOD,
            "cap_factor": CAP,
        },
        "items": items,
    }
    out = ROOT / "catalog.json"
    out.write_text(json.dumps(catalog, ensure_ascii=False, indent=1))
    capped = sum(i["capped"] for i in items)
    cats = len({i["category"] for i in items})
    print(f"{len(items)} items, {cats} categories, {capped} capped -> {out}")


if __name__ == "__main__":
    main()
