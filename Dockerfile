FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /nightcat ./cmd/nightcat

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /nightcat /nightcat
EXPOSE 8080
ENTRYPOINT ["/nightcat"]
CMD ["-config", "/etc/nightcat/nightcat.json"]
