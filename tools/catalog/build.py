# Buduje internal/catalog/exercises.json z free-exercise-db (Unlicense) + polskich tłumaczeń.
#
#   curl -sL -o /tmp/exercises.json https://raw.githubusercontent.com/yuhonas/free-exercise-db/main/dist/exercises.json
#   GKEY=... python3 -I tools/catalog/translate.py /tmp/exercises.json tools/catalog/pl.json
#   python3 -I tools/catalog/build.py /tmp/exercises.json tools/catalog/pl.json internal/catalog/exercises.json
import json, re, sys

src, pl, out = sys.argv[1:4]
data = json.load(open(src))
tr = json.load(open(pl))
res = []
for x in data:
    t = tr.get(x["id"])
    if not t:
        continue
    name = t["name"].strip()
    # "Unoszenie … (Front Cable Raise)" → bez angielskiego dopisku, gdy to oryginalna nazwa.
    m = re.match(r"^(.*?)\s*\(([^)]*)\)$", name)
    if m and m.group(2).strip().lower() == x["name"].strip().lower() and m.group(1).strip():
        name = m.group(1).strip()
    res.append({
        "id": x["id"], "name": name, "en": x["name"], "cat": x["category"], "lvl": x["level"],
        "eq": x["equipment"] or "other", "mech": x["mechanic"] or "", "force": x["force"] or "",
        "prim": x["primaryMuscles"], "sec": x["secondaryMuscles"], "steps": t["instructions"],
        "img": len(x["images"]),
    })
res.sort(key=lambda e: e["name"].lower())
json.dump(res, open(out, "w"), ensure_ascii=False, separators=(",", ":"))
print(len(res), "ćwiczeń →", out)
