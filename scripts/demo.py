#!/usr/bin/env python3
"""Fills a local test instance with invented data (also used for the screenshots).

    scripts/demo.py http://localhost:8080 <setup or invitation token> <file for the login>

Creates the accounts "alex" and "kim" with a random password each and an
authenticator secret and writes both to the given file. They share a household,
and alex lets kim read the insurance. Only talks to localhost. Standard library only.
"""
import base64, datetime as dt, hashlib, hmac, http.cookiejar, json, os, secrets, struct, sys, time, urllib.parse, urllib.request

base, token, out = sys.argv[1].rstrip("/"), sys.argv[2], sys.argv[3]
if urllib.parse.urlsplit(base).hostname not in ("localhost", "127.0.0.1"):
    sys.exit("demo data is for localhost only")


class Policy(http.cookiejar.DefaultCookiePolicy):
    def return_ok_secure(self, cookie, request):  # localhost counts as secure, like in browsers
        return True


def browser():
    return urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar(Policy())))


alex, kim = browser(), browser()


def call(path, body, web=alex, **headers):
    raw = body if isinstance(body, bytes) else json.dumps(body).encode()
    req = urllib.request.Request(base + "/api" + path, raw, {"Content-Type": "application/json", "X-Requested-With": "coverstack", "Origin": base, **headers})
    try:
        with web.open(req) as r:
            data = r.read()
            return json.loads(data) if data else None
    except urllib.error.HTTPError as e:
        sys.exit(f"{path}: {e.code} {e.read().decode()}")


def totp(secret):
    mac = hmac.new(base64.b32decode(secret + "=" * (-len(secret) % 8)), struct.pack(">Q", int(time.time()) // 30), hashlib.sha1).digest()
    o = mac[-1] & 15
    return f"{(struct.unpack('>I', mac[o:o + 4])[0] & 0x7FFFFFFF) % 1_000_000:06d}"


today = dt.date.today()


def date(months, day):
    m = today.month - 1 + months
    return f"{today.year + m // 12}-{m % 12 + 1:02d}-{day:02d}"


def contract(kind, category, name, provider, euro, interval, first, **more):
    return call("/contracts", {"kind": kind, "category": category, "name": name, "provider": provider, "amount_cents": round(euro * 100), "interval": interval, "first_due": first, **more})


def covers(*rows):
    return [{"title": t, "limit": l, "included": l != "-"} for t, l in rows]


def sign_up(name, token, web):
    password = secrets.token_urlsafe(18)
    call("/auth/register", {"token": token, "username": name, "password": password}, web)
    seed = call("/me/totp/setup", {}, web)["secret"]
    call("/me/totp/enable", {"code": totp(seed)}, web)
    return {"username": name, "password": password, "totp_secret": seed}


logins = [sign_up("alex", token, alex)]
logins.append(sign_up("kim", call("/invites", {"role": "user"})["token"], kim))
fd = os.open(out, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
with os.fdopen(fd, "w") as f:
    json.dump(logins, f)

broker = {"name": "Kim Sommer", "role": "Versicherungsbüro", "phone": "+49 30 23125 001", "email": "kim.sommer@example.com"}
term = lambda months, notice=3: {"term_end": date(months, 28), "notice_months": notice, "renewal_months": 12}

contract("income", "salary", "Gehalt", "Musterwerk GmbH", 3480, 1, date(-6, 28), exceptions=[{"month": date(3, 28)[:7], "amount_cents": 174000, "note": "Unbezahlter Urlaub"}])
contract("income", "bonus", "Weihnachtsgeld", "Musterwerk GmbH", 1400, 12, f"{today.year}-11-28")
contract("income", "bonus", "Projektprämie", "Musterwerk GmbH", 900, 0, date(2, 15))
contract("income", "benefits", "Kindergeld", "Familienkasse", 259, 1, date(-6, 12))

main = contract("insurance", "liability", "Privathaftpflicht Familie", "Beispiel Versicherung", 74.9, 12, date(2, 1), number="PH-0000-1234", insured="Alex, Kim und Kind", deductible_cents=15000, contact=broker,
    claims_phone="+49 30 23125 999", portal="https://example.com/kundenportal", notes="Schaden immer zuerst telefonisch melden.", links=[{"title": "", "url": "https://paperless.example.com/documents/123/details"}], **term(5),
    details={"sum": 5_000_000_000, "persons": "family"}, coverages=covers(("Personen- und Sachschäden", "50 Mio. €"), ("Mietsachschäden", "10 Mio. €"), ("Schlüsselverlust", "50.000 €"), ("Gefälligkeitsschäden", "50 Mio. €"), ("Forderungsausfall", "50 Mio. €"), ("Drohnen über 250 g", "-")))
contract("insurance", "household", "Hausrat", "Beispiel Versicherung", 118.4, 12, date(4, 1), number="HR-0000-5678", contact=broker, **term(7), details={"sum": 6_500_000, "area": 92, "no_underinsurance": 1, "gross_negligence": 1, "bike_sum": 250_000}, coverages=covers(("Einbruch, Feuer, Leitungswasser", "65.000 €"), ("Fahrraddiebstahl", "2.500 €"), ("Elementarschäden", "-")))
contract("insurance", "car", "Kfz Kombi", "Muster Direkt", 142.35, 3, date(1, 1), number="KF-0000-9012", insured="Kombi, B-XX 0000", details={"car_cover": "full", "sum": 10_000_000_000, "deductible_partial": 15000, "deductible_full": 30000, "sf_liability": "SF 12", "sf_full": "SF 10", "mileage": 12000}, claims_phone="+49 30 23125 888", **term(12 - today.month or 12, 1), coverages=covers(("Schutzbrief", "Europa"), ("Marderschäden", "3.000 €"), ("Rabattschutz", "-")))
contract("insurance", "disability", "Berufsunfähigkeit", "Muster Leben", 68.2, 1, date(-6, 1), number="BU-0000-3456", contact=broker, details={"disability_type": "occupation", "pension": 180000, "until_year": today.year + 31, "gross_premium": 9700, "premium_growth": 300, "pension_growth": 200, "claim_growth": 150, "degree": 5000}, coverages=covers(("Nachversicherungsgarantie", "bis Alter 45"), ("Verzicht auf abstrakte Verweisung", "")))
contract("insurance", "legal", "Rechtsschutz", "Recht & Muster", 229, 12, date(9, 1), number="RS-0000-7890", deductible_cents=15000, **term(6), coverages=covers(("Privat", "unbegrenzt"), ("Beruf", "unbegrenzt"), ("Miete", "-")))
contract("insurance", "dental", "Zahnzusatz", "Muster Kranken", 21.5, 1, date(-6, 1), details={"prosthesis": 9000, "treatment": 10000, "prophylaxis": 16000}, coverages=covers(("Implantate", "90 %"), ("Zahnreinigung", "2 × im Jahr")))

contract("insurance", "combi", "Familienschutz", "Muster Direkt", 0, 12, date(5, 1), number="FS-0000-2468", contact=broker, **term(8), parts=[
    {"category": "accident", "name": "Unfall Kind", "amount_cents": 8400, "insured": "Kind", "details": {"base_sum": 10_000_000, "progression": 22500}, "coverages": covers(("Bergungskosten", "50.000 €"))},
    {"category": "travel", "amount_cents": 3900, "insured": "Alex, Kim und Kind", "details": {"trip_days": 56}, "coverages": covers(("Rücktransport", "unbegrenzt"), ("Gepäck", "-"))}])
contract("insurance", "combi", "Basisrente mit BU", "Muster Leben", 0, 1, date(-6, 1), number="RB-0000-1357", contact=broker, parts=[
    {"category": "retirement", "amount_cents": 15000, "details": {"pension_type": "ruerup", "start_year": today.year + 31, "balance": 620_000, "return": 400, "tax_rate": 3800, "pension_guaranteed": 24000}},
    {"category": "disability", "name": "BU-Zusatz", "amount_cents": 3800, "details": {"disability_type": "occupation", "pension": 70000, "until_year": today.year + 31, "degree": 5000}, "coverages": covers(("Beitragsbefreiung", ""))}])

rent = contract("expense", "housing", "Miete", "Hausverwaltung Muster", 1120, 1, date(-6, 3), contact={"name": "Robin Winter", "role": "Hausverwaltung", "phone": "+49 30 23125 120", "email": "verwaltung@example.com"})
power = contract("expense", "energy", "Strom", "Stadtwerke Beispiel", 84, 1, date(-6, 15), number="ST-0000-1111", **term(4, 1))
contract("expense", "telecom", "Internet & Mobilfunk", "Muster Telekom", 64.9, 1, date(-6, 5), **term(2, 1))
contract("expense", "mobility", "Tanken", "", 130, 1, date(-6, 10))
contract("expense", "tax", "Kfz-Steuer", "Zoll", 148, 12, date(3, 12))
contract("expense", "tax", "Rundfunkbeitrag", "", 55.08, 3, date(1, 15))
contract("expense", "streaming", "Musik-Abo", "", 17.99, 1, date(-6, 20))
contract("expense", "childcare", "Kita", "Kita Beispielstraße", 185, 1, date(-6, 1))
contract("saving", "etf", "ETF-Sparplan", "Musterbank", 250, 1, date(-6, 2), details={"income_use": "acc", "balance": 1_842_060, "return": 500, "cost": 20, "goal": 10_000_000, "goal_year": today.year + 15})
contract("saving", "savings", "Notgroschen", "Musterbank", 150, 1, date(-6, 2), details={"balance": 760_000, "interest": 175, "goal": 1_200_000, "goal_year": today.year + 3})
contract("saving", "retirement", "Altersvorsorgedepot", "Musterbank", 100, 1, date(1, 5), details={"pension_type": "depot", "start_year": today.year + 31, "return": 500, "children": 1, "children_until": today.year + 18})
contract("saving", "retirement", "Riester", "Muster Leben", 80, 1, date(-6, 1), contact=broker, details={"pension_type": "riester", "start_year": today.year + 31, "balance": 1_430_000, "return": 200, "income": 4_800_000, "children": 1, "children_until": today.year + 18, "pension_guaranteed": 11800})

call("/plans", {"category": "holiday", "name": "Sommerurlaub an der Ostsee", "start": date(7, 11), "end": date(7, 25), "notes": "", "items": [
    {"title": "Anzahlung Ferienhaus", "amount_cents": 42000, "due": date(1, 20)}, {"title": "Restzahlung Ferienhaus", "amount_cents": 98000, "due": date(6, 11)}, {"title": "Urlaubskasse", "amount_cents": 90000, "due": date(7, 11)}]})
call("/plans", {"category": "purchase", "name": "Neue Winterreifen", "start": date(10, 5), "end": None, "notes": "", "items": [{"title": "Reifen und Montage", "amount_cents": 52000, "due": date(10, 5)}]})

iso = today.isoformat()
for kind, name, bank, euro, liquid in (("checking", "Girokonto", "Musterbank", 2840.15, True), ("savings", "Notgroschen", "Musterbank", 7600, False), ("depot", "ETF-Depot", "Musterbank", 18420.6, False), ("loan", "Autokredit", "Autobank Beispiel", -6200, False)):
    call("/accounts", {"type": kind, "name": name, "bank": bank, "iban": "DE89370400440532013000" if kind == "checking" else "", "balance_cents": round(euro * 100), "balance_date": (today - dt.timedelta(days=12)).isoformat() if liquid else iso, "liquid": liquid, "history": [{"date": (today - dt.timedelta(days=12 + 30 * k)).isoformat(), "balance_cents": round(euro * (100 + 2 * k if kind == "loan" else 100 - 3 * k + (k * 7) % 5))} for k in range(1, 13)], "notes": ""})
call(f"/contracts/{main['id']}/documents", b"%PDF-1.4\n1 0 obj<</Type/Catalog>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n", **{"Content-Type": "application/octet-stream", "X-Filename": "Versicherungsschein%202026.pdf"})

# a household: rent and power move in, with budgets and a few expenses
home = call("/spaces", {"name": "Zuhause"})["id"]
call("/shares", {"username": "kim", "spaces": [home], "password": logins[0]["password"]})
call(f"/spaces/{home}/accept", {}, kim)


def get(path, web=alex):
    with web.open(base + "/api" + path) as r:
        return json.load(r)


ids = {m["username"]: m["user_id"] for m in next(s for s in get("/spaces") if s["id"] == home)["members"]}
for c in (rent, power):
    call(f"/contracts/{c['id']}/move", {"space": home})
food = call(f"/spaces/{home}/budgets", {"name": "Wocheneinkauf", "category": "groceries", "amount_cents": 62000, "start": date(-2, 1)})["id"]
fun = call(f"/spaces/{home}/budgets", {"name": "Ausflüge & Kino", "category": "leisure", "amount_cents": 12000, "start": date(-2, 1)})["id"]
for day, who, budget, title, euro in ((2, "kim", food, "Supermarkt", 96.4), (5, "alex", food, "Wochenmarkt", 41.85), (9, "kim", food, "Großeinkauf", 168.2), (12, "kim", fun, "Tierpark", 54), (14, "alex", food, "Supermarkt", 73.1), (16, "kim", fun, "Kino mit Popcorn", 71.5), (17, "kim", "", "Wasserhahn repariert", 89)):
    call(f"/spaces/{home}/spendings", {"budget_id": budget, "title": title, "amount_cents": round(euro * 100), "date": date(0, day), "paid_by": ids[who]}, kim)

# kim may read the insurance, including the documents, and nothing else
insurance = next(s["id"] for s in get("/spaces") if s["area"] == "insurance")
call("/shares", {"username": "kim", "spaces": [insurance], "password": logins[0]["password"]})
assert len(get(f"/spaces/{insurance}/contracts", kim)) == 8
print("demo data created, login in", out)
