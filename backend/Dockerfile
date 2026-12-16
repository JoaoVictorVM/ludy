FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ludy-bot ./cmd/bot \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ludy-admin ./cmd/admin

# distroless/static ships CA certificates and time zone data, and runs as a
# non-root user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ludy-bot /out/ludy-admin /
ENTRYPOINT ["/ludy-bot"]
