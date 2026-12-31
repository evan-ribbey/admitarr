ARG GO_IMAGE=golang:1.26.12-bookworm
FROM --platform=$BUILDPLATFORM ${GO_IMAGE} AS build
WORKDIR /src
COPY go.mod LICENSE license.go ./
COPY cmd ./cmd
COPY internal ./internal
RUN cp /etc/ssl/certs/ca-certificates.crt cmd/admitarr/trust/roots.pem
ARG TARGETOS TARGETARCH
ARG VERSION=dev
ARG REVISION=unknown
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w -X main.version=${VERSION} -X main.revision=${REVISION}" -o /out/admitarr ./cmd/admitarr

FROM scratch
ARG VERSION=dev
ARG REVISION=unknown
LABEL org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.source="https://github.com/evan-ribbey/admitarr" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}"
COPY --from=build /out/admitarr /admitarr
USER 65532:65532
EXPOSE 8484
HEALTHCHECK --interval=30s --timeout=4s CMD ["/admitarr","healthcheck"]
ENTRYPOINT ["/admitarr"]
CMD ["serve"]
