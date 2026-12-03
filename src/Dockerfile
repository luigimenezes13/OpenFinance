FROM golang:1.27-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# No devauth tag here: the fake sign-in does not exist in this image, so no
# configuration can turn it on.
RUN mkdir /out && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...

# The base image has the root certificates that Google and Pluggy need.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/ /
EXPOSE 8080
ENTRYPOINT ["/api"]
