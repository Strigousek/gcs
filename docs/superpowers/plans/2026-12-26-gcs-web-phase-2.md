# GCS na webu, fáze 2: hraní a úpravy

**Cíl:** Postavu jde na webu založit, hrát s ní a upravovat ji. Každá změna se hned uloží a jde vrátit.

**Spec:** `docs/superpowers/specs/2026-12-26-gcs-web-design.md`. Navazuje na `2026-12-26-gcs-web-phase-1.md` a platí
stejná omezení (hlavičky, lint pro tři systémy, žádné změny v `model/` a `ux/`).

## Rozhodnutí

- Klient neposílá upravenou postavu, ale **popis jedné změny** („uber 3 HP“). Pracovní proces ji provede nad modelem GCS,
  přepočítá, uloží stejně jako desktop (`Entity.Save`) a vrátí nové bajty i deník. Pravidla zůstávají jen v Go.
- Změna se provádí vždy nad **posledním uloženým stavem**. Uložení porovná verzi; když mezitím uložil někdo jiný, změna
  se provede znovu. Dva lidé si tak nepřepíšou různé věci, u téhož pole platí poslední zápis.
- Změna má náhodný klíč. Když se odpověď ztratí a klient ji pošle znovu, neprovede se dvakrát.
- **Historie** drží celé předchozí soubory (gzip), nejvýš 200 a 50 MB na postavu, a přežije restart. Vrácení až na začátek
  dá původní soubor bajt po bajtu. Nová změna zahodí to, co šlo zopakovat.
- Vrácení posílá verzi, kterou uživatel vidí. Když se neshoduje, nic se nevrátí a deník se načte znovu.
- Hodnoty polí popisuje jedna tabulka na typ položky, která slouží ke čtení i zápisu (`web/sheet/fields.go`).
- Meze hodnot jsou stejné jako v editorech desktopu. Číslo smí mít desetinnou čárku; čárka před přesně třemi číslicemi
  odděluje tisíce, jak se čísla na deníku ukazují.
- Body a předměty, které na deník dal jiný prvek (`IsGranted`), se nedají upravit ani smazat, stejně jako na desktopu.
- Otevřený deník se sám obnovuje: každých 10 s a po návratu na stránku se zeptá, jestli se změnila verze.

**Mimo tuto fázi:** hledání v knihovně (3), editory modifikátorů, předpokladů, bonusů a zbraní, nové techniky, portrét (4).

## Změny (`edit`)

| `op` | Pole | Co dělá |
|---|---|---|
| `pool` | `id`, `value` nebo `delta` | aktuální hodnota zásoby (HP, FP) |
| `attribute` | `id`, `value` | hodnota atributu, u zásoby její maximum |
| `profile` | `fields` | popis postavy |
| `points` | `value`, `reason` | záznam o získaných bodech |
| `edit` | `list`, `id`, `fields` | pole položky, u výhod a vybavení i zapnuté modifikátory |
| `adjust` | `list`, `id`, `field`, `delta` | body, úroveň, počet nebo použití o kus |
| `add` | `list`, `parent`, `container`, `fields` | nová položka nebo skupina |
| `delete` | `list`, `id` | smazání i s obsahem |
| `shift` | `list`, `id`, `delta` | pořadí mezi sourozenci |
| `move` | `list`, `id`, `to`, `parent` | do skupiny, ven, mezi neseným a ostatním vybavením |

`list` je `traits`, `skills`, `spells`, `carried`, `other` nebo `notes`.

| Cesta | Odpověď |
|---|---|
| `POST /api/characters/new` `{name, points}` | postava |
| `GET /api/characters/{id}?known=<verze>` | 204, pokud se verze nezměnila |
| `POST /api/characters/{id}/edits` `{key, edit}` | `{character, sheet}` |
| `POST /api/characters/{id}/undo`, `/redo` `{version}` | `{character, sheet}`, 409 při jiné verzi |

## Úkoly

- [ ] 1. `web/sheet`: `fields.go`, `edit.go`, protokol pracovního procesu, `Engine.Edit`, `Engine.New`; testy každé změny,
  mezí, chybných vstupů, zpětného načtení
- [ ] 2. `web/store`: migrace, `SaveEdit`, `Undo`, `Redo`; testy historie, souběhu, limitů a upgradu databáze z fáze 1
- [ ] 3. `web/server`: cesty, oprávnění, opakování při souběhu, klíč změny; testy
- [ ] 4. `web/ui`: fronta změn, hraní (HP, FP, použití, nasazení), režim úprav, formuláře, vrácení, nová postava; testy
- [ ] 5. Průchod v prohlížeči na počítači i mobilu, nezávislá kontrola, lint pro tři systémy, push
