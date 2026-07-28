FROM golang:1.26-alpine AS builder
WORKDIR /app
COPY go.mod ./
COPY *.go ./
RUN go build -o akafoe-openmensa .

FROM alpine:3.19
RUN adduser -D -u 1000 app && mkdir -p /var/lib/akafoe-openmensa && chown app:app /var/lib/akafoe-openmensa
USER app
COPY --from=builder /app/akafoe-openmensa /usr/local/bin/akafoe-openmensa
EXPOSE 8080
VOLUME ["/var/lib/akafoe-openmensa"]
ENTRYPOINT ["akafoe-openmensa", "-listen", "0.0.0.0", "-cache-dir", "/var/lib/akafoe-openmensa"]
