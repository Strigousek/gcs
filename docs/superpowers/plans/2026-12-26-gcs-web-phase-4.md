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

## Kořist

- Kořist se ukládá jako soubor postavy, ze kterého se používá jen ostatní vybavení, poznámky a jméno, místo a sezení
  v profilu. Úpravy, knihovna i historie tak fungují beze změny. Sloupce `kind` a `shared` v tabulce `characters`.
- Vytváří ji a upravuje GM. Hráči vidí jen tu, kterou jim ukáže, a jen si z ní berou.
- `POST /api/transfers` {`key`, `from`, `to`, `list`, `id`, `quantity`} předá vybavení mezi postavami a kořistí. Obě strany
  se uloží naráz. Zpět/vpřed platí jen pro jednu stranu; omyl se napraví předáním zpátky.
- Soubory `.loot` z desktopu jdou nahrát i stáhnout.
- Mimo tuto fázi: prodej a nákup s rozměňováním peněz.

## Editory

- `POST /api/characters/{id}/details` vrátí modifikátory, bonusy, zbraně, výchozí hodnoty, techniku a předpoklady položky ve
  tvaru ze souboru postavy. Operace `edit` a `add` je berou zpátky jako další pole. Co formuláře neznají, zůstane v JSON,
  jak bylo. Pošle se jen část, která se změnila, a platí poslední zápis.
- Server ověří čísla a texty zbraní, kterým by model nerozuměl a potichu je zahodil.
- Modifikátory z knihovny (`.adm`, `.eqm`) jsou v hledání jako seznamy `traitModifiers` a `equipmentModifiers`.
- Technika se zakládá operací `add` s `technique`. Vypínač bonusů je pole `switchedOn`. Portrét je operace `portrait`,
  prohlížeč ho předtím zmenší na 512 px.
- Mimo tuto fázi: přidávání bonusů, které dávají celou výhodu, dovednost nebo kouzlo (upravit jde jen jejich síla), studium,
  nastavení deníku, vlastní atributy a tělo.

## Úkoly

- [x] Šablony
- [x] Tisk a export
- [x] Kalkulačky
- [x] Kořist
- [x] Editory
