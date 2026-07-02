# Multi-stage build: compile the Go server (and optionally bundle the built
# client) into a small runtime image.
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

FROM alpine:3.20
WORKDIR /app
COPY --from=server-build /out/arenacast-server /app/arenacast-server
COPY --from=client-build /client/dist /app/client
EXPOSE 8080
ENTRYPOINT ["/app/arenacast-server"]
