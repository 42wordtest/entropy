FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal ./internal
COPY services/payment-service ./services/payment-service
RUN CGO_ENABLED=0 go build -trimpath -o /payment-service ./services/payment-service

FROM scratch
COPY --from=build /payment-service /payment-service
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/payment-service"]
