mod-tidy:
    go mod tidy

fmt-check:
    gofmt -d -e -s .

vet pkgs="./...": fmt-check
    go vet {{ pkgs }}
