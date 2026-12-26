# GCS na webu: návrh

Schváleno 26. 12. 2026 (varianta A, herní skupina).

## Záměr

Postavy z GCS mají být dostupné v prohlížeči, na počítači i na mobilu, pro jednu herní skupinu. Každý hráč vidí a
upravuje své postavy, GM vidí postavy všech. Web počítá přesně stejně jako desktopová aplikace a používá stejné
soubory `.gcs`, takže se dá mezi webem a desktopem volně přecházet.

## Cíle a necíle

- Web používá stávající pravidla (`model/gurps`), žádné výpočty se nepíšou podruhé.
- Desktopová aplikace zůstává funkční a její zdrojáky se mění co nejméně, aby šlo přebírat novinky z původního GCS.
- Provoz je jeden program a jedna datová složka (nebo jeden Docker kontejner).
- Mimo rozsah: veřejná registrace, současná úprava jedné postavy více lidmi, prohlížeč PDF, editor vzhledu deníku.
- Selhání by bylo: jiné číslo než na desktopu, ztráta dat z nahraného souboru, hráč vidí cizí postavu.

## Zvažované přístupy

- **A. Server v Go a nové webové rozhraní (zvoleno).** Přesné výpočty a stejné soubory; potřebuje server a nové
  obrazovky.
- **B. Vše v prohlížeči (WebAssembly).** Offline, ale jádro se tak dnes nepřeloží (`toolbox/xos`, `purego`).
- **C. Přenos obrazu desktopu.** Rychlé, ale nepoužitelné na mobilu a s jednou běžící aplikací na uživatele.

## Fáze

1. **Základ (tento plán):** účty, seznam postav, nahrání, stažení, smazání, zobrazení celého deníku.
2. **Hraní a úpravy:** úpravy deníku, vrácení změn, automatické ukládání.
3. **Knihovna:** hledání v knihovně GCS a přidávání položek.
4. **Pokročilé:** editory, šablony, tisk a export, kalkulačky, kořist.

Každá další fáze dostane vlastní plán.

## Stavba

- `cmd/gcsweb`: spustitelný server.
- `web/sheet`: načte bajty `.gcs`, přepočítá je jádrem a vrátí data deníku pro prohlížeč.
- `web/store`: SQLite (uživatelé, přihlášení, postavy).
- `web/server`: HTTP API, přihlašování, práva, servírování rozhraní.
- `web/ui`: React a TypeScript (Vite); výsledek sestavení je součástí binárky.

Data deníku mají vlastní tvar pro web místo převzetí dat pro exportní šablony. Ta jsou soukromá, vázaná na šablony a
fáze 2 bude potřebovat jiná pole. Cena je mapování, které je podobné tomu v `model/gurps/export`.

## Pravidla

- **Soubor je pravda.** Ukládají se původní bajty; stažení vrací přesně to, co bylo nahráno.
- **Jádro je jednouživatelské a soubory obsahují skripty.** Výpočty běží po jednom v odděleném procesu, který server
  po 10 sekundách nebo při překročení 1 GiB paměti (jen Linux) ukončí. Takový soubor se odmítne a server běží dál.
- **Účty.** První účet je GM a vyžaduje kód, který server vypíše do logu. Další účty zakládá GM.
- **Práva.** Hráč pracuje jen se svými postavami, GM se všemi. Cizí postava se hráči hlásí jako neexistující.
- **Bezpečnost.** Hesla argon2id (8 až 128 znaků), přihlášení v HttpOnly cookie na 30 dní, v databázi jen jeho otisk.
  Změna hesla ruší ostatní přihlášení. Zápisy z cizích webů se odmítají. Po 10 chybných pokusech na jméno za
  15 minut se přihlašování na to jméno pozastaví. Provoz mimo domácí síť vyžaduje HTTPS (reverzní proxy).
- **Limity.** Soubor nejvýše 20 MiB.
- **Jazyk.** Rozhraní česky, texty v jednom souboru; obsah postav a názvy atributů zůstávají, jak jsou v souboru.
