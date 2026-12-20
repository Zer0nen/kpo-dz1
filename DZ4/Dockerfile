FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN mkdir -p /out/data && touch /out/data/.keep && CGO_ENABLED=0 go build -trimpath -o /out/ ./cmd/...

FROM scratch
ARG SERVICE
COPY --from=build /out/${SERVICE} /server
COPY --from=build --chown=65532:65532 /out/data /data
USER 65532:65532
ENTRYPOINT ["/server"]
