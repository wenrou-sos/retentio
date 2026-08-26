FROM golang:1.24.0-bookworm

ENV GOTOOLCHAIN=local
WORKDIR /workspace

COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build ./...

CMD ["bash"]
