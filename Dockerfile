FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ENV CGO_ENABLED=0
RUN go build -trimpath -ldflags="-s -w" -o /out/arta-api ./cmd/api \
 && go build -trimpath -ldflags="-s -w" -o /out/arta-migrate ./cmd/migrate \
 && go build -trimpath -ldflags="-s -w" -o /out/arta-notify ./cmd/notify \
 && go build -trimpath -ldflags="-s -w" -o /out/arta-healthcheck ./cmd/healthcheck

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /usr/local/bin/
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/arta-api"]
