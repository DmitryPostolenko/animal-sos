FROM golang:1.27.3-bookworm@sha256:dc0963f32053e4bc451d24d87e3892d42d01021b61f093e98eb95c0352bb84b0 AS dependencies
WORKDIR /src
ENV GOTOOLCHAIN=local CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download

FROM dependencies AS tooling
COPY cmd ./cmd
COPY internal ./internal
CMD ["go", "test", "./..."]

FROM dependencies AS mocks
RUN go install github.com/matryer/moq@v0.8.1

FROM tooling AS lint
COPY --from=golangci/golangci-lint:v2.16.0@sha256:8e228091f8898f4c47250baee41ec2a45efe3a4e8d34872a3d041b05ce86ff93 /usr/bin/golangci-lint /usr/local/bin/
COPY .golangci.yaml ./

FROM tooling AS build
RUN --mount=type=cache,id=animal-sos-go-build,target=/root/.cache/go-build \
    go build -trimpath -o /out/api ./cmd/api \
    && go build -trimpath -o /out/worker ./cmd/worker \
    && go build -trimpath -o /out/admin-bootstrap ./cmd/admin-bootstrap \
    && go build -trimpath -o /out/media-upload ./cmd/media-upload \
    && go build -trimpath -o /out/media-worker ./cmd/media-worker

FROM scratch AS runtime
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/api /api
COPY --from=build /out/worker /worker
COPY --from=build /out/admin-bootstrap /admin-bootstrap
COPY --from=build /out/media-upload /media-upload
USER 65532:65532
EXPOSE 8080
CMD ["/api"]

FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS media-system
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates libvips-tools=8.16.1-1+deb13u2 \
    && rm -rf /var/lib/apt/lists/*

FROM media-system AS media-tooling
WORKDIR /src
ENV GOTOOLCHAIN=local CGO_ENABLED=0 GOPATH=/go PATH=/usr/local/go/bin:$PATH
COPY --from=tooling /usr/local/go /usr/local/go
COPY --from=tooling /go/pkg/mod /go/pkg/mod
COPY --from=tooling /src /src
# Generated test sources may be owner-only in the build context.
RUN chmod -R a+rX /src

FROM media-system AS media-runtime
COPY --from=build /out/media-worker /media-worker
USER 65532:65532
EXPOSE 8080
CMD ["/media-worker"]
