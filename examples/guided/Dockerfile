ARG KESSOKU_IMAGE=ghcr.io/q1ngyang/rustdesk-api-kessoku:v3.1.0
ARG STARRY_IMAGE=ghcr.io/q1ngyang/rustdesk-server-starry:1.1.16-patch-v1.4.0@sha256:fccefeea541e4ef24bbcb2eceae271e782c8a131563ca6c2c57589c130f005c7
FROM ${STARRY_IMAGE} AS starry
FROM ${KESSOKU_IMAGE}
USER 0
WORKDIR /app
COPY --from=starry /usr/bin/hbbs /usr/bin/hbbr /usr/bin/rustdesk-utils /usr/bin/starry-control-agent /app/
RUN mkdir -p deployment && chown 65534:65534 deployment && chmod 0700 deployment
USER 65534:65534
CMD ["./kessoku-api", "setup"]
