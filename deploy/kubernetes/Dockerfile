# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY cli/go.mod cli/go.sum ./
COPY cli/operator/go.mod cli/operator/go.sum ./operator/
RUN cd operator && go mod download && go mod verify
COPY cli/ ./
ARG TARGETOS TARGETARCH VERSION=dev
RUN cd operator && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -buildid= -X main.version=$VERSION" -o /zek-operator .

# Solo el binario: sin shell, sin gestor de paquetes y sin root.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
LABEL org.opencontainers.image.source="https://github.com/dgtovar24/zek" org.opencontainers.image.title="Zek Operator" org.opencontainers.image.licenses="MIT"
COPY LICENSE /LICENSE
COPY --from=build /zek-operator /zek-operator
USER 65532:65532
EXPOSE 8081
ENTRYPOINT ["/zek-operator"]
