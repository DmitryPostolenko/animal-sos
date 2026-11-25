FROM golang:1.27.3-bookworm@sha256:dc0963f32053e4bc451d24d87e3892d42d01021b61f093e98eb95c0352bb84b0 AS tooling
WORKDIR /src
ENV GOTOOLCHAIN=local CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
CMD ["go", "test", "./..."]

FROM tooling AS build
RUN go build -trimpath -o /out/api ./cmd/api \
    && go build -trimpath -o /out/worker ./cmd/worker \
    && go build -trimpath -o /out/admin-bootstrap ./cmd/admin-bootstrap

FROM scratch AS runtime
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/api /api
COPY --from=build /out/worker /worker
COPY --from=build /out/admin-bootstrap /admin-bootstrap
USER 65532:65532
EXPOSE 8080
CMD ["/api"]
