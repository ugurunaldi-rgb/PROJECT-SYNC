# syntax=docker/dockerfile:1
# One image for both roles: `serve` (API + panel) and `worker` (sync runs).
# Stateless: all state is in Postgres; customer data only streams through (ADR-0002).

FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/cloudsync ./cmd/cloudsync

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/cloudsync /usr/local/bin/cloudsync
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/cloudsync"]
CMD ["serve", "--addr", ":8080"]
