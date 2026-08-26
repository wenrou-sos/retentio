FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/retentio ./cmd/retentio

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/retentio /app/retentio
ENV RETENTIO_ADDRESS=0.0.0.0:8080
ENV RETENTIO_DATABASE=/app/data/retentio.db
EXPOSE 8080
ENTRYPOINT ["/app/retentio"]
