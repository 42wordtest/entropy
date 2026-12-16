FROM mirror.gcr.io/library/golang:1.27-alpine@sha256:5f45016684b61f62471a0fb44e9f5db16a4583df2cd2897c8e601123415c124d AS build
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
