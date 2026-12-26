# Tłumaczy nazwy i instrukcje ćwiczeń (free-exercise-db) na polski przez Gemini.
import json, os, sys, time, urllib.request, concurrent.futures as cf

src, out = sys.argv[1], sys.argv[2]
key = os.environ["GKEY"]
data = json.load(open(src))
done = json.load(open(out)) if os.path.exists(out) else {}
todo = [x for x in data if x["id"] not in done]
print("do zrobienia:", len(todo), flush=True)

SCHEMA = {"type": "ARRAY", "items": {"type": "OBJECT", "properties": {
    "id": {"type": "STRING"}, "name": {"type": "STRING"},
    "instructions": {"type": "ARRAY", "items": {"type": "STRING"}}},
    "required": ["id", "name", "instructions"]}}

PROMPT = """Przetłumacz na naturalny polski język, jakim mówią trenerzy personalni na polskich siłowniach.
- "name": krótka, popularna polska nazwa ćwiczenia (np. "Barbell Squat" → "Przysiad ze sztangą",
  "Pushups" → "Pompki", "Lat Pulldown" → "Ściąganie drążka wyciągu górnego"). Jeśli w Polsce używa się
  nazwy angielskiej (np. "Face pull", "Good morning", "Hip thrust"), zostaw ją, ewentualnie z polskim opisem w nawiasie.
- "instructions": każdy krok przetłumacz zwięźle, w 2. osobie l.poj. ("Stań…", "Opuść…"). Zachowaj liczbę kroków.
- "id" przepisz bez zmian.
Zwróć tablicę JSON w tej samej kolejności.

"""

def call(batch):
    items = [{"id": x["id"], "name": x["name"], "instructions": x["instructions"]} for x in batch]
    body = json.dumps({"contents": [{"parts": [{"text": PROMPT + json.dumps(items, ensure_ascii=False)}]}],
        "generationConfig": {"responseMimeType": "application/json", "responseSchema": SCHEMA, "temperature": 0.2}}).encode()
    for attempt in range(8):
        for model in ["gemini-flash-latest", "gemini-flash-lite-latest"]:
            try:
                req = urllib.request.Request(
                    f"https://generativelanguage.googleapis.com/v1beta/models/{model}:generateContent",
                    data=body, headers={"Content-Type": "application/json", "X-goog-api-key": key})
                r = json.load(urllib.request.urlopen(req, timeout=120))
                txt = "".join(p.get("text", "") for p in r["candidates"][0]["content"]["parts"])
                res = json.loads(txt)
                ids = {x["id"] for x in batch}
                res = [x for x in res if x["id"] in ids and x["name"].strip()]
                if len(res) >= len(batch) - 1:
                    return res
            except Exception as e:
                print("retry", attempt, model, str(e)[:120], flush=True)
        time.sleep(2 + attempt * 2)
    return []

batches = [todo[i:i + 15] for i in range(0, len(todo), 15)]
with cf.ThreadPoolExecutor(2) as ex:
    for res in ex.map(call, batches):
        for x in res:
            done[x["id"]] = {"name": x["name"].strip(), "instructions": [s.strip() for s in x["instructions"] if s.strip()]}
        json.dump(done, open(out, "w"), ensure_ascii=False, indent=0)
        print("gotowe:", len(done), flush=True)
