FROM golang:1.22-alpine AS builder

RUN apk add --no-cache curl unzip

# Install Terraform
ARG TERRAFORM_VERSION=1.9.2
RUN curl -fsSL https://releases.hashicorp.com/terraform/${TERRAFORM_VERSION}/terraform_${TERRAFORM_VERSION}_linux_amd64.zip -o terraform.zip \
    && unzip terraform.zip -d /usr/local/bin/ \
    && rm terraform.zip \
    && chmod +x /usr/local/bin/terraform

WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app ./cmd/main.go

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /usr/local/bin/terraform /usr/local/bin/terraform
COPY --from=builder /app /app
EXPOSE 8095
ENTRYPOINT ["/app"]
