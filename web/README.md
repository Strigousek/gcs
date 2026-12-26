# GCS on the web

A server that shows GCS character sheets in a browser, for one gaming group. It calculates with the same code as the
desktop application and stores the same `.gcs` files, byte for byte. Players see their own characters; the GM sees
everyone's.

The user interface is in Czech; all of its texts are in `ui/src/strings.ts`.

## Running it

Building needs Go and Node.js 22 or later:

```
web/build.sh
./gcsweb
```

Then open <http://localhost:8080>. On the first start the server prints a setup code, which creating the GM account
asks for. The GM adds the players on the "Hráči" page.

| Flag    | Default          | Purpose                                                          |
| ------- | ---------------- | ---------------------------------------------------------------- |
| `-addr` | `localhost:8080` | The address to listen on; `:8080` accepts other computers        |
| `-data` | `gcsweb-data`    | The directory with everything the server stores                  |

With Docker, from the root of the source tree:

```
docker build -f web/Dockerfile -t gcsweb .
docker run -p 8080:8080 -v gcsweb-data:/data gcsweb
```

To reach it from the internet, put it behind a reverse proxy that provides HTTPS and sets `X-Forwarded-Proto`. The
server itself only speaks HTTP. To back it up, stop it and copy the data directory.

## Developing

Run `go run ./cmd/gcsweb` (with `GOEXPERIMENT=simd`) and, in `web/ui`, `npm install` and `npm run dev`. The latter
serves the client with live reloading and passes API requests on to the former.

- `sheet` turns a character file into the JSON the client shows. It does so in a worker process, which is the same
  executable started again: the model is written for one thread, and the scripts in a file could hang or crash it. The
  server kills a worker that takes over 10 seconds or, on Linux only, over 1 GiB of memory.
- `store` is the SQLite database.
- `server` is the HTTP API, with logins and permissions.
- `ui` is the client. `ui/src/types.ts` mirrors the JSON of `sheet` and `store`.
