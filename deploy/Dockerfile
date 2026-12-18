FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/versatile-actions ./cmd/versatile-actions

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/versatile-actions /versatile-actions
USER nonroot
EXPOSE 7788
ENTRYPOINT ["/versatile-actions"]
CMD ["server","--config","/etc/versatile-actions/config.json"]
