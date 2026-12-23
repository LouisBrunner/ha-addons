tidy:
    go mod tidy

check pkgs="./...":
    gofmt -d -e -s .
    go vet {{ pkgs }}
    go tool staticcheck {{ pkgs }}
