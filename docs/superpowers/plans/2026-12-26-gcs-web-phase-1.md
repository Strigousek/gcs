# GCS na webu, fáze 1: plán implementace

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** Přihlášený hráč nahraje `.gcs`, vidí v prohlížeči celý přepočítaný deník a soubor si zase stáhne; GM vidí všechny.

**Architecture:** Go server nad `model/gurps`, SQLite, React SPA vložená do binárky přes `go:embed`.

**Tech Stack:** Go 1.27, `modernc.org/sqlite` (bez CGO), `golang.org/x/crypto/argon2`, React 19, Vite, TypeScript, Vitest, Playwright pro ověření.

**Spec:** `docs/superpowers/specs/2026-12-26-gcs-web-design.md`

## Global Constraints

- Každý `.go` soubor má MPL hlavičku; komentáře do 120 sloupců; formátuje `golangci-lint fmt`.
- `GOEXPERIMENT=simd`, `CGO_ENABLED=0`. Go testy a build musí projít i bez Node a bez sestaveného UI.
- Testy s více gorutinami jsou v `TestRace` svého balíčku.
- Soubor nejvýše 20 MiB, heslo 8 až 128 znaků, přihlášení 30 dní, 10 chybných pokusů za 15 minut na jméno.
- Chyby API: `{"error":"<kód>"}`; české texty jsou jen v `web/ui/src/strings.ts`.

## Review Focus

- Poškozený nebo cizí soubor: srozumitelná chyba, nic se neuloží (Task 1, 3).
- Hráč zkusí cizí ID postavy u čtení, stažení i smazání: vždy 404 (Task 3).
- Dva deníky otevřené zároveň: žádný souběh nad jádrem (Task 1).
- Jméno postavy s diakritikou, lomítkem nebo prázdné: stažení má platný název souboru (Task 3).
- Přihlášení vyprší při práci: rozhraní ukáže přihlášení, ne prázdnou stránku (Task 4).

### Task 1: Data deníku (`web/sheet`)

**Files:** Create `web/sheet/sheet.go`, `web/sheet/build.go`; Test `web/sheet/sheet_test.go`, `web/sheet/race_test.go`

**Produces:** `sheet.Init(dataDir string)`, `sheet.Load(data []byte) (*Sheet, error)`, `sheet.ErrInvalid`. JSON v camelCase; čísla, která mají jednotku nebo formát, jsou text.

- [x] Testy: `issue767.gcs` dá jméno `Issue 767` a ST `10`; hodnoty se rovnají přímému dotazu do jádra; poškozený JSON, prázdný soubor a jiný typ souboru vrátí `ErrInvalid`; souběžné načtení projde s `-race`
- [x] Implementace: `fs.FS` nad bajty, jeden `sync.Mutex`, `recover` na chybu
- [x] Commit

### Task 2: Úložiště (`web/store`)

**Files:** Create `web/store/store.go`; Test `web/store/store_test.go`

**Produces:** `Open(path)`, `User{ID, Name, Role}`, `Character{ID, OwnerID, OwnerName, Name, Points, UpdatedAt}`; metody `CreateFirstUser`, `CreateUser`, `UserByName`, `Users`, `SetPassword`, `CreateSession`, `SessionUser`, `DeleteSession`, `AddCharacter`, `Characters(ownerID)` (0 = všechny), `Character`, `CharacterData`, `DeleteCharacter`; `ErrNotFound`, `ErrExists`

- [x] Testy: data přežijí znovuotevření; první uživatel jde založit jen jednou; jména bez ohledu na velikost písmen; vypršelé přihlášení neplatí; `SetPassword` ruší ostatní přihlášení; bajty postavy se vrátí beze změny
- [x] Implementace, commit

### Task 3: HTTP API (`web/server`, `cmd/gcsweb`)

**Files:** Create `web/server/{server,auth,characters,static}.go`, `cmd/gcsweb/main.go`; Test `web/server/server_test.go`

**Produces:**

| Cesta | Kdo | Odpověď |
|---|---|---|
| `GET /api/session` | kdokoli | `{user, needsSetup}` |
| `POST /api/setup` `{code,name,password}` | kdokoli s kódem | `{user}` |
| `POST /api/login`, `POST /api/logout` | kdokoli | `{user}` / 204 |
| `POST /api/password` `{current,password}` | přihlášený | 204 |
| `GET, POST /api/users`, `POST /api/users/{id}/password` | GM | seznam / uživatel / 204 |
| `GET, POST /api/characters` | přihlášený | seznam / postava (tělo jsou bajty souboru) |
| `GET /api/characters/{id}` | vlastník, GM | `{character, sheet}` |
| `GET /api/characters/{id}/file`, `DELETE /api/characters/{id}` | vlastník, GM | soubor / 204 |

- [x] Testy: celý průchod; práva pro každou cestu; špatný kód; limit pokusů; cizí origin; velikost; název souboru; stažené bajty se shodují
- [x] Implementace, commit

### Task 4: Rozhraní (`web/ui`)

**Files:** Create `web/ui` (Vite projekt), `web/ui/embed.go`

- [x] Testy (Vitest): vypršelé přihlášení vede na přihlášení; tabulka schová obsah zabalené skupiny; chyby mají český text
- [x] Obrazovky: první spuštění, přihlášení, postavy, deník, hráči (GM), změna hesla
- [x] Commit

### Task 5: Sestavení a ověření

**Files:** Create `web/build.sh`, `web/Dockerfile`, `web/README.md`

- [x] Sestavit binárku, projít ji v Chromiu na šířce počítače i mobilu, zkontrolovat snímky
- [x] `go test ./...`, race testy, lint pro tři systémy, commit a push
