FROM golang:1.27-alpine AS build
ARG SERVICE
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN mkdir -p /out/data && touch /out/data/.keep && CGO_ENABLED=0 go build -trimpath -o /out/server ./cmd/${SERVICE}

FROM scratch
COPY --from=build /out/server /server
COPY --from=build --chown=65532:65532 /out/data /data
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/server"]
