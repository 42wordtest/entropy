FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal ./internal
COPY services/account-service ./services/account-service
RUN CGO_ENABLED=0 go build -trimpath -o /account-service ./services/account-service

FROM scratch
COPY --from=build /account-service /account-service
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/account-service"]
