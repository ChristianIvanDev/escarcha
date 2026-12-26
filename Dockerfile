FROM golang:1.27-alpine AS obra
WORKDIR /obra
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /salida/ ./cmd/caja ./cmd/receptor

FROM alpine:3.24
RUN adduser -D -H escarcha && install -d -o escarcha /datos
COPY --from=obra /salida/ /usr/local/bin/
USER escarcha
ENV ESCARCHA_DATOS=/datos
CMD ["receptor"]
