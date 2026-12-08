FROM golang:1.26-alpine3.23 AS build

RUN apk add --no-cache build-base git npm rsync

WORKDIR /src
COPY . /src
RUN make

FROM alpine:3.23

RUN apk add --no-cache git subversion mercurial breezy openssh tini
COPY --from=build /src/.build/bin/houndd /bin/houndd

VOLUME ["/data"]

EXPOSE 6080

ENTRYPOINT ["/sbin/tini", "--", "/bin/houndd", "-conf", "/data/config.json"]
