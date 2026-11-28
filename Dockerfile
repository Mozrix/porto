FROM golang:1.23-alpine AS build

WORKDIR /src

COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/portfolio ./cmd/web

FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app

COPY --from=build /out/portfolio /app/portfolio

ENV PORT=8080
ENV ENV=production

EXPOSE 8080

USER nonroot:nonroot

ENTRYPOINT ["/app/portfolio"]
