# GCS on the web

A server for playing with and editing GCS character sheets in a browser, for one gaming group. It calculates with the
same code as the desktop application and stores the same `.gcs` files, which can be uploaded and downloaded at any time.
Players have access to their own characters; the GM to everyone's.

Every change is saved at once and can be undone, back to the last 200 changes or 50 MB of each character.

The user interface is in Czech; all of its texts are in `ui/src/strings.ts`.

## Running it

Building needs Go and Node.js 22 or later:

```
web/build.sh
./gcsweb
```

On Windows, `web\build.ps1` gets the latest changes with `git pull`, unless given `-NoPull`, and builds it without running
the client's tests. With `-Run`, it also starts the application described below:

```
powershell -ExecutionPolicy Bypass -File web\build.ps1 -Run
```

Then open <http://localhost:8080>. On the first start the server prints a setup code, which creating the GM account
asks for. The GM adds the players on the "Hráči" page.

| Flag            | Default                         | Purpose                                                                    |
| --------------- | ------------------------------- | -------------------------------------------------------------------------- |
| `-addr`         | `localhost:8080`                | The address to listen on; `:8080` accepts other computers                  |
| `-data`         | `gcsweb-data`                   | The directory with everything the server stores                            |
| `-library`      |                                 | A directory with a GCS library to use as it is, instead of downloading one |
| `-library-repo` | `Strigousek/gcs_master_library` | The GitHub repository to download the library from                         |

On its first start the server downloads the GCS Master Library, about 200 MB once unpacked, into `library` in the data
directory. It works without it meanwhile. After that, the library only changes when the GM updates it on the "Knihovna"
page, which gets the latest commit of the repository's default branch.

With Docker, from the root of the source tree:

```
docker build -f web/Dockerfile -t gcsweb .
docker run -p 8080:8080 -v gcsweb-data:/data gcsweb
```

To reach it from the internet, put it behind a reverse proxy that provides HTTPS and sets `X-Forwarded-Proto`. The
server itself only speaks HTTP. To back it up, stop it and copy the data directory.

### As a Windows application

`cmd/gcsapp` is the same server with a window of its own, which the WebView2 that comes with Windows draws. `web\build.ps1`
builds it as `GCS.exe`. It takes the same flags, so a shortcut to `GCS.exe -addr :8080` lets the players in. By default,
it keeps its data in `gcsweb-data` next to the executable, where it also writes `gcs.log`. On the first start, there is
no setup code to enter. Closing the window asks whether to quit or to leave the server running, with an icon next to the
clock.

`rsrc_windows_*.syso` hold its icon and manifest. Run `go generate` in `cmd/gcsapp` after changing `winres.json`.

## Developing

Run `go run ./cmd/gcsweb` (with `GOEXPERIMENT=simd`) and, in `web/ui`, `npm install` and `npm run dev`. The latter
serves the client with live reloading and passes API requests on to the former.

- `host` puts the parts below together, for both `cmd/gcsweb` and `cmd/gcsapp`.
- `sheet` turns a character file into the JSON the client shows. It does so in a worker process, which is the same
  executable started again: the model is written for one thread, and the scripts in a file could hang or crash it. The
  server kills a worker that takes over 10 seconds or, on Linux only, over 1 GiB of memory.
  The client sends each edit as a description of a single change (`sheet/edit.go`), which the worker applies to the
  latest stored file. `sheet/fields.go` lists what can be edited.
  `sheet/library.go` reads the library and copies items from it to a sheet, asking what the desktop application asks:
  which modifiers to use and what to put in place of `@names@`.
  `sheet/details.go` reads and writes the parts of an item with forms of their own (modifiers, features, weapons,
  defaults and prerequisites) in their file form, which `ui/src/details.ts` describes the fields of.
  `sheet/loot.go` moves equipment between characters and loot, which is kept as a character file too.
  `sheet/template.go` applies templates of the library, `sheet/export.go` exports a character with the library's output
  templates, and `sheet/calculate.go` runs the calculators.
- `library` downloads the library and searches it. All of its items are kept in memory.
- `store` is the SQLite database, including the history of each character.
- `server` is the HTTP API, with logins and permissions.
- `ui` is the client. `ui/src/types.ts` mirrors the JSON of `sheet`, `store` and `library`.
