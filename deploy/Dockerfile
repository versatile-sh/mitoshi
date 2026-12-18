ARG BINARY_STAGE=build
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w" -o /out/versatile-actions ./cmd/versatile-actions

FROM scratch AS prebuilt
COPY versatile-actions /out/versatile-actions

FROM ${BINARY_STAGE} AS binary

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=binary /out/versatile-actions /versatile-actions
USER nonroot
EXPOSE 7788
ENTRYPOINT ["/versatile-actions"]
CMD ["server","--config","/etc/versatile-actions/config.json"]
