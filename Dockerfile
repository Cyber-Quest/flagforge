# Build enxuto: binário estático em imagem scratch.
#
# A imagem final não tem shell nem wget; o healthcheck do compose usa um
# segundo binário (`-health`), gerado do mesmo módulo.
FROM golang:1.25-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/flagforge ./cmd/server \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/flagforge-health ./cmd/health

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/flagforge /usr/local/bin/flagforge
COPY --from=build /out/flagforge-health /usr/local/bin/flagforge-health

USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/flagforge"]
