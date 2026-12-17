FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.work ./
COPY backend/go.mod backend/go.sum ./backend/
COPY protocol/go.mod protocol/go.sum ./protocol/
COPY tools/node-simulator/go.mod tools/node-simulator/go.sum ./tools/node-simulator/
COPY protocol/*.go protocol/metric_types.json ./protocol/
COPY protocol/schemas ./protocol/schemas
COPY backend/cmd ./backend/cmd
COPY backend/internal ./backend/internal
COPY backend/migrations ./backend/migrations
RUN CGO_ENABLED=0 go build -trimpath -o /out/server ./backend/cmd/server

FROM alpine:3
RUN addgroup -S envirohub && adduser -S -G envirohub envirohub
WORKDIR /app
COPY --from=build /out/server /app/server
USER envirohub
ENTRYPOINT ["/app/server"]
CMD ["serve"]
