FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/cse-server ./cmd/server

FROM alpine:3.21
# poppler-utils: pdftotext/pdftoppm for filings; tesseract: OCR of scanned filings (FILINGS_OCR=off disables).
RUN apk add --no-cache ca-certificates tzdata poppler-utils tesseract-ocr tesseract-ocr-data-eng
WORKDIR /app
COPY --from=builder /out/cse-server /app/cse-server
EXPOSE 8090
ENV PORT=8090
ENTRYPOINT ["/app/cse-server"]
