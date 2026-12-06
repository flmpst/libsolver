PREFIX ?= /usr
LIBDIR ?= $(PREFIX)/lib
INCDIR ?= $(PREFIX)/include

.PHONY: all test shared test-c clean

all: test shared test-c

test:
	go test -v ./...

shared:
	mkdir -p build
	CGO_ENABLED=1 go build -buildmode=c-shared -o build/libsolver.so ./capi

test-c: shared
	gcc -Wall -Wextra -Werror -Icapi capi/test_capi.c -Lbuild -lsolver -Wl,-rpath,build -o build/test_capi
	./build/test_capi

clean:
	rm -rf build
