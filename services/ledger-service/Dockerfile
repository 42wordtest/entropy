FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal ./internal
COPY services/ledger-service ./services/ledger-service
RUN CGO_ENABLED=0 go build -trimpath -o /ledger-service ./services/ledger-service

FROM scratch
COPY --from=build /ledger-service /ledger-service
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/ledger-service"]
