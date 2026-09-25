FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download
COPY apps/api/ ./
RUN CGO_ENABLED=1 go build -o /out/mira-api ./cmd/api

FROM debian:bookworm-slim
ARG ORT_VERSION=1.29.0
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl \
    && curl -sSL "https://github.com/microsoft/onnxruntime/releases/download/v${ORT_VERSION}/onnxruntime-linux-x64-${ORT_VERSION}.tgz" \
       | tar -xz -C /tmp \
    && cp /tmp/onnxruntime-linux-x64-${ORT_VERSION}/lib/libonnxruntime.so* /usr/local/lib/ \
    && ldconfig \
    && rm -rf /tmp/onnxruntime-linux-x64-${ORT_VERSION} \
    && apt-get purge -y curl \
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
