FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/cronpilot ./cmd/cronpilot

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && addgroup -S app && adduser -S -G app app
COPY --from=build /out/cronpilot /usr/local/bin/cronpilot
USER app
EXPOSE 8080
ENTRYPOINT ["cronpilot"]
CMD ["api"]
