IMG ?= ghcr.io/parth-bhadra/gpu-infer-scheduler:latest

.PHONY: build run test docker-build deploy clean

build:
	go build -o bin/controller ./cmd/controller/

run: build
	./bin/controller --metrics-bind-address=:8080 --health-probe-bind-address=:8081

test:
	go test ./... -v -count=1

docker-build:
	docker build -t $(IMG) .

deploy:
	kubectl apply -f config/crd/
	kubectl apply -f config/rbac/

install-crd:
	kubectl apply -f config/crd/inferencejob.yaml

sample:
	kubectl apply -f config/samples/llama3-7b.yaml

clean:
	rm -rf bin/
	kubectl delete -f config/crd/ --ignore-not-found
	kubectl delete -f config/rbac/ --ignore-not-found
