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

## Tisk a export

- Tiskne prohlížeč, který umí i PDF; list má pro tisk vlastní vzhled bez ovládání.
- `GET /api/characters/{id}/export?template=…` vyrobí soubor podle šablony z `Output Templates` v knihovně stejným kódem
  jako desktop. Když šablona dá portrét do zvláštního souboru, přijde ZIP. Výsledek se vždy jen stahuje, aby se skripty
  ze šablony nespustily na adrese aplikace.

## Kalkulačky

- `POST /api/characters/{id}/calculate` {`calculator`, `inputs`} → vstupy, výsledky a poznámky podle klíčů; texty má klient.
  Počítá balík `model/gurps/calculator`. Vstupy, které klient nepošle, se vezmou z postavy.
- Skok, hod, pochod, pád, srážka, výbuch, plošný útok a kužel, trhavina, odchylka.
- Proti desktopu chybí poutání při nárazu, přejetí a výběr odkrytých částí těla u výbuchu.

## Úkoly

- [x] Šablony
- [x] Tisk a export
- [x] Kalkulačky
- [ ] Kořist
- [ ] Editory
