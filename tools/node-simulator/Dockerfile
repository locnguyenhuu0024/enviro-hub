FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.work ./
COPY backend/go.mod backend/go.sum ./backend/
COPY protocol/go.mod protocol/go.sum ./protocol/
COPY tools/node-simulator/go.mod tools/node-simulator/go.sum ./tools/node-simulator/
COPY protocol/*.go protocol/metric_types.json ./protocol/
COPY protocol/schemas ./protocol/schemas
COPY tools/node-simulator/*.go ./tools/node-simulator/
RUN CGO_ENABLED=0 go build -trimpath -o /out/node-simulator ./tools/node-simulator

FROM alpine:3
COPY --from=build /out/node-simulator /usr/local/bin/node-simulator
ENTRYPOINT ["/usr/local/bin/node-simulator"]
