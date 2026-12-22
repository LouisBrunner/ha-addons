tidy:
    go mod tidy

vet pkgs="./...":
    gofmt -d -e -s {{ parent_dir(pkgs) }}
    go vet {{ pkgs }}
    go tool staticcheck {{ pkgs }}
