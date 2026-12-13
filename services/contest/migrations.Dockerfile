FROM ghcr.io/pressly/goose:v3.30.0@sha256:be517314f6a530e7e8eb2b026e3607b05ca92742a791e64fb79901d9618f2236
COPY services/contest/migrations/ /migrations/
USER 65532:65532
ENV GOOSE_DRIVER=postgres
ENTRYPOINT ["/usr/local/bin/goose", "-dir", "/migrations"]
CMD ["up"]
