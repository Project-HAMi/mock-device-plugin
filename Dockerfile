FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm AS gobuild
# Go module proxy. Defaults to the public proxy; override for faster builds
# behind a slow network, e.g.:
#   docker build --build-arg GOPROXY=https://goproxy.cn,direct .
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY}
ARG VERSION=unknown
ARG TARGETOS
ARG TARGETARCH
ADD . /device-plugin
RUN cd /device-plugin && CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -ldflags "-X main.gitDescribe=${VERSION}" -o ./k8s-device-plugin cmd/k8s-device-plugin/main.go

FROM ubuntu:26.04
RUN apt-get update && apt-get -y upgrade && rm -rf /var/lib/apt/lists/*
# Service manager of the base image, unused here.
RUN rm /usr/bin/pebble
WORKDIR /root/
COPY --from=gobuild /device-plugin/k8s-device-plugin .
CMD ["./k8s-device-plugin", "-logtostderr=true", "-stderrthreshold=INFO", "-v=5", "--device-config-file=/device-config.yaml"]
