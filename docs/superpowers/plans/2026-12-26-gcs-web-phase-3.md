# GCS na webu, fáze 3: knihovna

**Cíl:** Na webu jde hledat v knihovně GCS (GCS Master Library) a přidávat z ní položky na deník.

**Spec:** `docs/superpowers/specs/2026-12-26-gcs-web-design.md`. Navazuje na `2026-12-26-gcs-web-phase-2.md` a platí
stejná omezení (hlavičky, lint pro tři systémy, žádné změny v `model/` a `ux/`).

## Rozhodnutí

- Knihovna **není součástí programu**. Server ji při prvním startu stáhne z GitHubu (`Strigousek/gcs_master_library`,
  poslední commit) do `<data>/library`. Mezitím běží bez ní. Dál se mění, jen když ji GM aktualizuje na stránce „Knihovna“.
- `-library <složka>` použije existující knihovnu a nikdy ji nemění, `-library-repo` vybere jiný repozitář.
- Nová verze se stáhne a načte vedle staré a teprve pak ji nahradí. Když se to nepovede, zůstane stará.
- Rejstřík všech položek (asi 52 700) je v paměti. Načte ho pracovní proces za necelé 2 s.
- Přidání z knihovny je **další druh změny** (`take`): uloží se, jde vrátit a při ztracené odpovědi se neprovede dvakrát.
- Ptá se na totéž co desktop: modifikátory a texty místo `@jména@`. Nevyplněný text zůstane k doplnění. U skupiny, kde je
  výběr povinný, se bez něj položka nepřidá. Stejná dovednost nebo kouzlo na deníku dostane body místo druhého řádku.
- Položky si pamatují zdroj pod jménem původní knihovny, aby je desktop poznal a uměl synchronizovat.
- Názvy v knihovně jsou anglicky a nepřekládají se.

**Mimo tuto fázi:** šablony (`.gct`), samostatné modifikátory, synchronizace položek s knihovnou.

## Rozhraní

| `op` | Pole | Co dělá |
|---|---|---|
| `take` | `list`, `parent`, `file`, `id`, `answers` | přidá kopii položky z knihovny |

`answers` má pro každou část položky (podle ID) `fields` se změněnými poli a `names` s texty.

| Cesta | Odpověď |
|---|---|
| `GET /api/library` | stav: počet položek, knihy, průběh stahování, chyba |
| `GET /api/library/items?list=&q=&book=` | prvních 60 položek a celkový počet |
| `POST /api/library/update` | 202, jen GM |
| `POST /api/characters/{id}/parts` | na co se u položky zeptat, podle dosavadních odpovědí |

## Úkoly

- [x] 1. `web/sheet`: čtení knihovny, otázky, `take`; testy
- [x] 2. `web/library`: stažení, výměna, hledání; testy včetně souběhu
- [x] 3. `web/server`: cesty a oprávnění; testy
- [x] 4. `web/ui`: stránka Knihovna, hledání a přidávání na deníku; testy
- [x] 5. Stažení a načtení skutečné knihovny, průchod v prohlížeči na počítači i mobilu, lint pro tři systémy
