ARG BUILD_FROM=ghcr.io/home-assistant/amd64-base:latest
FROM ${BUILD_FROM}

ARG GO_THINGY_REPO="https://github.com/matst80/go-thingy.git"
ARG GO_THINGY_REF="main"

RUN apk add --no-cache --virtual .build-deps go git \
    && git clone --depth 1 --branch "${GO_THINGY_REF}" "${GO_THINGY_REPO}" /tmp/go-thingy \
    && cd /tmp/go-thingy \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /usr/local/bin/go-thingy . \
    && rm -rf /tmp/go-thingy /root/go \
    && apk del .build-deps

COPY run.sh /run.sh
RUN chmod a+x /run.sh

CMD [ "/run.sh" ]
