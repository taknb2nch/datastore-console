FROM --platform=$BUILDPLATFORM node:24-bookworm-slim AS frontend
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-bookworm AS backend
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=frontend /src/frontend/dist ./web/dist
ARG VERSION
ARG TARGETOS
ARG TARGETARCH
RUN --mount=type=bind,target=/context \
    --mount=type=cache,target=/root/.cache/go-build \
    version="${VERSION:-$(env -u VERSION make -sC /context version)}" && \
    version="${version:-dev}" && \
    echo "Building version $version" && \
    CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -tags embed_ui -ldflags "-X datastore-console/backend/api.version=${version}" -o /out/datastore-console ./cmd/datastore-console

FROM scratch
COPY --from=backend /out/datastore-console /datastore-console
USER 65532:65532
ENV HTTP_ADDR=0.0.0.0:8080
EXPOSE 8080
ENTRYPOINT ["/datastore-console"]
