# Imagem do servidor de upload remoto do OdontoArch.
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /servidor-upload .

FROM scratch
COPY --from=build /servidor-upload /servidor-upload
USER 65534:65534
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s CMD ["/servidor-upload", "saude"]
ENTRYPOINT ["/servidor-upload"]
