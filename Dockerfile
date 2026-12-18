FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -o /bin/fieldnode ./cmd/fieldnode && \
    CGO_ENABLED=0 go build -trimpath -o /bin/simulator ./cmd/simulator

FROM scratch
COPY --from=build /bin/fieldnode /bin/simulator /
USER 65532:65532
ENTRYPOINT ["/fieldnode"]
