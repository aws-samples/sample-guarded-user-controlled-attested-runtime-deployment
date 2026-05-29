FROM golang:1.24-alpine AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o server .

FROM alpine:latest
COPY --from=build /app/server /server
COPY aws_nitro_root.pem /aws_nitro_root.pem
EXPOSE 8090
CMD ["/server"]
