FROM node:22-alpine AS web-build
WORKDIR /web
COPY frontend/package.json ./
RUN npm install
COPY frontend/ ./
RUN npm run build

FROM golang:1.25-alpine AS go-build
WORKDIR /app/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=web-build /web/dist/ ./webdist/dist/
RUN CGO_ENABLED=0 go build -buildvcs=false -o /out/teef ./cmd/teef

FROM alpine:3.21
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=go-build /out/teef /usr/local/bin/teef
EXPOSE 8080
ENTRYPOINT ["teef"]
CMD ["--addr", ":8080"]
