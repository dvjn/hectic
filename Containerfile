FROM --platform=$BUILDPLATFORM docker.io/library/busybox:1.38.0@sha256:850f8d5ddea5167d5818f023fbbf809d9dcffc9d3c844e597e26b27b401ab7d5 AS layout
ARG TARGETARCH
COPY dist/${TARGETARCH}/hectic /tmp/hectic
COPY dist/public /tmp/public
RUN install -Dm0555 /tmp/hectic /out/usr/local/bin/hectic \
    && mkdir -p /out/app && cp -r /tmp/public /out/app/public \
    && install -d -o 65532 -g 65532 -m 0700 /out/app/storage /out/app/storage/app /out/app/storage/logs \
    && install -d -m 1777 /out/tmp

FROM scratch

COPY --from=layout /out/ /

USER 65532:65532
WORKDIR /app
EXPOSE 8000

# Settings that hold only in the container; the app's own defaults are in
# bootstrap/env.go.
ENV SERVER_HOST=0.0.0.0 \
    SERVER_PORT=8000 \
    SESSION_SECURE_COOKIE=true

ENTRYPOINT ["/usr/local/bin/hectic"]
CMD ["start"]
