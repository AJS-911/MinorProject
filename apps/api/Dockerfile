FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download
COPY apps/api/ ./
RUN CGO_ENABLED=1 go build -o /out/mira-api ./cmd/api

FROM debian:bookworm-slim
ARG TARGETARCH
ARG ORT_VERSION=1.29.0
ARG ORT_WHEEL_URL_AMD64=https://files.pythonhosted.org/packages/96/eb/e6968f5e41aac3125f2ff5708855f09cb0b70d85ed3115b625b0b58305ba/onnxruntime-1.29.0-cp312-cp312-manylinux_2_28_x86_64.whl
ARG ORT_WHEEL_SHA256_AMD64=2b80d8c7ec2cc7438e4da3760b88c24568cba72c9ace96d668800a6c79419acb
ARG ORT_WHEEL_URL_ARM64=https://files.pythonhosted.org/packages/30/12/4be0e345d38fe707a701ca07e8f63c05b152a2e6285d1e43a7faf63fedd2/onnxruntime-1.29.0-cp312-cp312-manylinux_2_28_aarch64.whl
ARG ORT_WHEEL_SHA256_ARM64=d2fb19e848f7c33ed8d3182b52504aaa11c5e8da438bbb47296f85b133cbcf6b
RUN case "${TARGETARCH:-amd64}" in \
        amd64) wheel_url="${ORT_WHEEL_URL_AMD64}"; wheel_sha256="${ORT_WHEEL_SHA256_AMD64}" ;; \
        arm64) wheel_url="${ORT_WHEEL_URL_ARM64}"; wheel_sha256="${ORT_WHEEL_SHA256_ARM64}" ;; \
        *) echo "unsupported architecture ${TARGETARCH}" && exit 1 ;; \
    esac \
    && apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl unzip \
    && curl -fsSL -o /tmp/onnxruntime.whl "${wheel_url}" \
    && echo "${wheel_sha256}  /tmp/onnxruntime.whl" | sha256sum -c - \
    && unzip -j /tmp/onnxruntime.whl "onnxruntime/capi/libonnxruntime.so.${ORT_VERSION}" -d /usr/local/lib \
    && ln -s "libonnxruntime.so.${ORT_VERSION}" /usr/local/lib/libonnxruntime.so \
    && ldconfig \
    && rm /tmp/onnxruntime.whl \
    && apt-get purge -y curl unzip \
    && apt-get autoremove -y \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --system --create-home mira
WORKDIR /app
COPY --from=build /out/mira-api /app/mira-api
COPY ml/models/mira_risk_model.onnx ml/models/model_metadata.json /app/models/
ENV MODEL_PATH=/app/models/mira_risk_model.onnx
ENV MODEL_METADATA_PATH=/app/models/model_metadata.json
ENV ONNXRUNTIME_LIB_PATH=/usr/local/lib/libonnxruntime.so
USER mira
EXPOSE 8080
CMD ["/app/mira-api"]
