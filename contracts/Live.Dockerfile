FROM tooling AS build
RUN --mount=type=cache,id=animal-sos-go-build,target=/root/.cache/go-build \
    go test -c -o /tmp/case-contracts.test ./internal/integration

FROM validator
COPY --from=build /tmp/case-contracts.test /usr/local/bin/
CMD ["case-contracts.test", "-test.run", "^TestCaseResponseContracts$", "-test.count=1", "-test.v"]
