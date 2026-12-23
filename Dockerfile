# syntax=docker/dockerfile:1

FROM node:24-alpine AS web
WORKDIR /src/apps/web
COPY apps/web/package.json apps/web/package-lock.json ./
RUN npm ci
COPY apps/web ./
ARG VITE_MOCK_PAYMENTS=true
ENV VITE_MOCK_PAYMENTS=${VITE_MOCK_PAYMENTS}
RUN npm run build

FROM golang:1.26-alpine AS api
WORKDIR /src/services/api
COPY services/api/go.mod services/api/go.sum ./
RUN go mod download
COPY services/api ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/swimming-api ./cmd/server \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/swimming-migrate ./cmd/migrate \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/swimming-seed ./cmd/seed

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -H -u 10001 swimming
WORKDIR /app
COPY --from=api /out/swimming-api /app/swimming-api
COPY --from=api /out/swimming-migrate /app/swimming-migrate
COPY --from=api /out/swimming-seed /app/swimming-seed
COPY --from=web /src/apps/web/dist /app/web
COPY ops/render/entrypoint.sh /app/entrypoint.sh
RUN chmod 755 /app/entrypoint.sh /app/swimming-api /app/swimming-migrate /app/swimming-seed
USER swimming
EXPOSE 10000
ENTRYPOINT ["/app/entrypoint.sh"]
