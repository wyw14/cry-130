FROM golang:1.26.2
ENV GOPROXY=off GOSUMDB=off
WORKDIR /src
COPY go.mod go.sum ./
COPY vendor ./vendor
COPY . .
RUN go build -mod=vendor -o /usr/local/bin/geowell ./cmd/geowell
CMD ["/usr/local/bin/geowell"]
