FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY config/ config/
COPY gen/ gen/
COPY internal/ internal/
ENV CGO_ENABLED=0
ARG TARGETOS TARGETARCH
ARG VERSION=dev
RUN --mount=type=cache,target=/root/.cache/go-build \
    GOOS=$TARGETOS GOARCH=$TARGETARCH go build -mod=readonly -trimpath -ldflags="-X github.com/guycole/daring-cyclops/internal/buildinfo.Version=$VERSION" -o /out/ ./cmd/cyclops ./cmd/cyclopsd

FROM scratch
LABEL org.opencontainers.image.source="https://github.com/guycole/daring-cyclops"
COPY --from=build /out/ /
USER 65532:65532
EXPOSE 50051
HEALTHCHECK --interval=15s --timeout=4s --start-period=5s --retries=3 \
    CMD ["/cyclops", "ping", "-server", "127.0.0.1:50051", "-timeout", "2s"]
ENTRYPOINT ["/cyclopsd"]
CMD ["-listen", "0.0.0.0:50051"]
