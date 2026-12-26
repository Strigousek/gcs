# Build from the root of the source tree: docker build -f web/Dockerfile -t gcsweb .
FROM node:22-alpine AS ui
WORKDIR /src/web/ui
COPY web/ui/package.json web/ui/package-lock.json ./
RUN npm ci --no-fund --no-audit
COPY web/ui ./
RUN npm run build

FROM golang:1.27-alpine AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=ui /src/web/ui/dist web/ui/dist
RUN GOEXPERIMENT=simd CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /gcsweb ./cmd/gcsweb
RUN mkdir /data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=server /gcsweb /gcsweb
COPY --from=server --chown=nonroot:nonroot /data /data
ENV HOME=/data
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/gcsweb", "-addr", ":8080", "-data", "/data"]
