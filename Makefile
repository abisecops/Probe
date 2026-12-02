APP := probe

.PHONY: run build test clean
run:
	go run .
build:
	go build -o $(APP) .
test:
	go test ./...
clean:
	rm -f $(APP)
