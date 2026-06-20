ARG NODE_BASE_IMAGE=node:20-alpine
ARG GO_BASE_IMAGE=golang:1.26.2-alpine

# Stage 1: Frontend build
FROM ${NODE_BASE_IMAGE} AS frontend
WORKDIR /app/web
COPY web/package*.json ./
RUN npm ci --silent
COPY web/ .
RUN npm run build

# Stage 2: Go build
FROM ${GO_BASE_IMAGE} AS gobuild
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /app/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o aicam .

# Stage 3: Runtime
FROM python:3.11-slim
WORKDIR /app
RUN apt-get update && apt-get install -y --no-install-recommends ffmpeg && rm -rf /var/lib/apt/lists/*
COPY --from=gobuild /app/aicam .
COPY pyserver/requirements.txt ./pyserver/
RUN pip install -r pyserver/requirements.txt --no-cache-dir
COPY pyserver/ ./pyserver/
RUN mkdir -p data/db data/thumbnails data/snapshots
EXPOSE 8080
CMD ["./aicam"]
