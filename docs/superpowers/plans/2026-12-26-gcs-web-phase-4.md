# GCS web – fáze 4: pokročilé funkce

**Cíl:** Doplnit do webu to, kvůli čemu se zatím musí otevírat desktopová aplikace: šablony, tisk a export,
kalkulačky, kořist a podrobné editory.

**Spec:** `docs/superpowers/specs/2026-12-26-gcs-web-design.md`

Každá část se odesílá hned, jak je hotová.

## Šablony

- Šablona (`.gct`) se hledá v knihovně podle jména souboru. Server ji čte až při použití.
- `POST /api/characters/{id}/template` z dosavadních rozhodnutí spočítá, co by šablona udělala: strom položek, volby a
  jestli jsou splněné, otázky, body. Nic si nepamatuje; klient se po každé změně ptá znovu.
- Úprava `template` {`file`, `picks`, `skips`, `answers`, `force`, `replaceAncestry`} ji uplatní stejně jako desktop:
  volby nahradí vybranými položkami, stejné dovednosti a kouzla sloučí, převezme tělo a na přání vypne dosavadní rasu.
- Nesplněná volba jde obejít (`force`), povinný modifikátor ne.
- Proti desktopu jde navíc odškrtnout cokoli, co by šablona přidala. Náhodný profil podle rasy se negeneruje.

## Úkoly

- [x] Šablony
- [ ] Tisk a export
- [ ] Kalkulačky
- [ ] Kořist
- [ ] Editory
