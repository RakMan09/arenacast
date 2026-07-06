# Multi-stage build: compile the Go server and bundle the built client +
# spectator so a single container hosts the whole demo (API + both UIs), with
# built-in demo bots keeping matches always-live.
FROM golang:1.22 AS server-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/arenacast-server ./server

FROM node:22-alpine AS client-build
WORKDIR /client
COPY client/package*.json ./
RUN npm install
COPY client/ ./
RUN npm run build

FROM node:22-alpine AS spectator-build
WORKDIR /spectator
COPY spectator/package*.json ./
RUN npm install
COPY spectator/ ./
# Mounted at /spectator/ by the server, so assets must use that base path.
RUN BASE_PATH=/spectator/ npm run build

FROM alpine:3.20
WORKDIR /app
COPY --from=server-build /out/arenacast-server /app/arenacast-server
COPY --from=client-build /client/dist /app/client
COPY --from=spectator-build /spectator/dist /app/spectator
ENV ADDR=":8080" \
    CLIENT_DIR="/app/client" \
    SPECTATOR_DIR="/app/spectator" \
    MIN_PLAYERS="2" \
    MAX_PLAYERS="4" \
    QUICK_START_MS="1500" \
    DEMO_BOTS="6" \
    DEMO_CHEATERS="1"
EXPOSE 8080
ENTRYPOINT ["/app/arenacast-server"]
