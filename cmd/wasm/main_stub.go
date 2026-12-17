//go:build !js

package main

import "fmt"

func main() {
	fmt.Println("cncsim wasm entrypoint; build with GOOS=js GOARCH=wasm")
}
