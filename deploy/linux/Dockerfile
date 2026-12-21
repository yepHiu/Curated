# The build context is the verified Linux runtime, never the repository.
FROM debian:bookworm-slim
RUN set -eu; \
    intel_driver=""; \
    if [ "$(dpkg --print-architecture)" = amd64 ]; then intel_driver=intel-media-va-driver; fi; \
    apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates curl ffmpeg tzdata $intel_driver \
    && rm -rf /var/lib/apt/lists/* \
    && install -d -o 10001 -g 10001 -m 0700 /data /data/config /data/data /data/logs /data/cache
WORKDIR /opt/curated
COPY curated container.json LICENSE-Curated.txt ./
COPY frontend-dist/ ./frontend-dist/
ENV CURATED_DATA_DIR=/data HOME=/data
USER 10001:10001
EXPOSE 8081
HEALTHCHECK --interval=15s --timeout=4s --start-period=30s --retries=3 \
  CMD ["curl", "--noproxy", "*", "-fsS", "-o", "/dev/null", "http://127.0.0.1:8081/api/health"]
ENTRYPOINT ["/opt/curated/curated"]
CMD ["-config", "/opt/curated/container.json"]
