import csv
import json
import re
import sys
import time
import urllib.parse
import urllib.request

RETAILER = "94d98382-42c3-11e6-9419-52540010b608"
URL = "https://search.edadeal.io/api/v4/search"
UA = (
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 "
    "(KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36"
)

CATEGORIES = [
    ("buckwheat", "гречка", r"^(гречка|крупа гречневая)"),
    ("rice", "рис", r"^рис\b"),
    ("millet", "пшено", r"^(пшено|крупа пшен)"),
    ("oat_flakes", "овсяные хлопья", r"^хлопья овсяные|^овсяные хлопья"),
    ("pearl_barley", "перловая крупа", r"^(крупа )?перлов"),
    ("peas", "горох", r"^горох"),
    ("beans", "фасоль", r"^фасоль(?!.*стручк)"),
    ("lentils", "чечевица", r"^чечевица"),
    ("pasta", "макароны", r"^макарон"),
    ("flour", "мука пшеничная", r"^мука пшеничная"),
    ("eggs", "яйца куриные", r"^яйц"),
    ("chicken_whole", "тушка цыпленка", r"тушка"),
    ("chicken_legs", "окорочка", r"окороч|голень"),
    ("chicken_liver", "печень куриная", r"^печень"),
    ("minced_meat", "фарш", r"^фарш"),
    ("pollock", "минтай", r"минтай"),
    ("hake", "хек", r"\bхек"),
    ("herring", "сельдь", r"^сельдь"),
    ("canned_fish", "скумбрия консервы", r"скумбри.*(ж/б|консерв|натуральн|в масле|240|250)"),
    ("saury", "сайра", r"^сайра"),
    ("milk", "молоко", r"^молоко\b(?!.*(сгущ|кокос|овсян|миндал|соев|детск|коктейл|шоколад|банан|клубни))"),
    ("kefir", "кефир", r"^кефир"),
    ("cottage_cheese", "творог", r"^творог"),
    ("sour_cream", "сметана", r"^сметана"),
    ("cheese", "сыр полутвердый", r"^сыр"),
    ("butter", "масло сливочное", r"^масло сливочное"),
    ("sunflower_oil", "масло подсолнечное", r"^масло подсолнечное"),
    ("potato", "картофель", r"^картофель"),
    ("cabbage", "капуста белокочанная", r"^капуста белокочан"),
    ("carrot", "морковь", r"^морковь"),
    ("beet", "свекла", r"^св[её]кла"),
    ("onion", "лук репчатый", r"^лук репчат"),
    ("garlic", "чеснок", r"^чеснок"),
    ("cucumber", "огурцы", r"^огурц"),
    ("tomato", "помидоры", r"^(помидор|томат)ы?\b(?!.*паст)"),
    ("apple", "яблоки", r"^яблок"),
    ("banana", "бананы", r"^банан"),
    ("orange", "апельсины", r"^апельсин"),
    ("frozen_veg", "овощная смесь замороженная", r"(смесь|овощи).*(заморож|мексикан|гавай)"),
    ("green_peas", "горошек зеленый", r"^горош(ек|ек зел)"),
    ("corn", "кукуруза консервированная", r"^кукуруза"),
    ("tomato_paste", "томатная паста", r"^(паста томатная|томатная паста)"),
    ("bread_rye", "хлеб ржаной", r"^хлеб"),
    ("loaf", "батон", r"^батон"),
    ("sugar", "сахар", r"^сахар"),
    ("salt", "соль", r"^соль"),
    ("tea", "чай черный", r"^чай ч[её]рн"),
]

EXCLUDE = re.compile(
    r"кафе|с курицей|с мясом|с говядиной|с овощами|по-купечески|"
    r"быстроразвар|в пакетиках|киноа|салат|готов|копч|шашлык|"
    r"маринов|детск|плавлен|десерт|сырок|батончик|солен|сол[её]н|квашен|крем-суп",
    re.I,
)


def search(text):
    q = urllib.parse.urlencode({
        "addContent": "true",
        "excludeAlcohol": "true",
        "groupBy": "sku_or_meta",
        "limit": 60,
        "offset": 0,
        "retailerUuid": RETAILER,
        "text": text,
    })
    req = urllib.request.Request(
        f"{URL}?{q}",
        headers={
            "User-Agent": UA,
            "Origin": "https://edadeal.ru",
            "Referer": "https://edadeal.ru/moskva/retailers/5ka",
        },
    )
    for attempt in range(4):
        try:
            with urllib.request.urlopen(req, timeout=30) as r:
                return json.load(r)
        except (ConnectionError, TimeoutError, OSError):
            time.sleep(2 + attempt * 3)
    raise RuntimeError(f"search failed: {text}")


def grams(title, qty, unit):
    if re.search(r"цена за 1 кг|, 1 кг$", title, re.I):
        return 1000.0, "кг"
    m = re.search(r"(\d+(?:[.,]\d+)?)\s*(кг|г|л|мл)\b", title)
    if m:
        v, u = float(m.group(1).replace(",", ".")), m.group(2)
        return v * {"кг": 1000, "г": 1, "л": 1000, "мл": 1}[u], u
    if qty and unit in ("г", "мл"):
        return qty, unit
    if qty and unit in ("кг", "л"):
        return qty * 1000, unit
    return None, unit


def price(p):
    new = p.get("new", {})
    if new.get("type") == "range":
        return new["from"] / 100, new["to"] / 100
    if "value" in new:
        return new["value"] / 100, new["value"] / 100
    return None, None


raw, rows = {}, []
for slug, query, pattern in CATEGORIES:
    data = search(query)
    raw[slug] = data
    rx = re.compile(pattern, re.I)
    for it in data.get("items", []):
        title = it.get("title") or ""
        if not rx.search(title.lower()) or EXCLUDE.search(title):
            continue
        lo, hi = price(it.get("priceData", {}))
        if hi is None:
            continue
        is_eggs = slug == "eggs"
        m = re.search(r"(\d+)\s*шт", title) if is_eggs else None
        g, unit = grams(title, it.get("quantity"), it.get("quantityUnit"))
        rows.append({
            "category": slug,
            "title": title,
            "price_min_rub": lo,
            "price_max_rub": hi,
            "pack_g_or_ml": g,
            "pack_pcs": int(m.group(1)) if m else None,
            "rub_per_kg_max": round(hi / g * 1000, 2) if g else None,
            "discount_pct": it.get("discountPercent"),
            "uuid": it.get("uuid"),
        })
    print(slug, len(data.get("items", [])), file=sys.stderr)
    time.sleep(0.8)

with open(sys.argv[1], "w") as f:
    json.dump(raw, f, ensure_ascii=False)
with open(sys.argv[2], "w", newline="") as f:
    w = csv.DictWriter(f, fieldnames=list(rows[0]))
    w.writeheader()
    w.writerows(rows)
print(f"rows {len(rows)}", file=sys.stderr)
