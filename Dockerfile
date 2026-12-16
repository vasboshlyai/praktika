FROM golang:1.22-alpine AS build
WORKDIR /src
COPY . .
RUN go mod tidy && CGO_ENABLED=0 go build -o /bank .

FROM alpine:3.20
WORKDIR /app
COPY --from=build /bank /app/bank
COPY templates /app/templates
EXPOSE 8080
CMD ["/app/bank"]
