FROM mirror.gcr.io/library/golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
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
