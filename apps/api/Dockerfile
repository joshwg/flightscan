FROM golang:1.24.5 AS builder

WORKDIR /src
COPY . .

WORKDIR /src/apps/api
RUN go build -o /out/flightscan-api .

FROM debian:bookworm-slim

WORKDIR /app
COPY --from=builder /out/flightscan-api ./flightscan-api

ENV HTTP_ADDRESS=:8080
ENV DATABASE_PATH=/data/flightscan.db
EXPOSE 8080

CMD ["./flightscan-api"]