# 1) build the Svelte SPA
FROM node:26-alpine AS frontend
WORKDIR /app/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
COPY locales/ /app/locales/
RUN npm run build

# 2) build the Go binary with the SPA embedded
FROM golang:1.26-alpine AS backend
WORKDIR /app/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=frontend /app/frontend/build ./internal/web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /mxmail ./cmd/mxmail

# 3) imapsync does the mail transfer, so its official image is the runtime
FROM gilleslamiral/imapsync@sha256:ece980cb0fd2806369975d2989a3e8d9fbf28d632cdd45a05961a1e511612ed5
COPY --from=backend /mxmail /usr/local/bin/mxmail
EXPOSE 8080
CMD ["mxmail"]
