//go:build !windows

package main

import "fmt"

// main identifies the supported installer platform on other systems.
func main() { fmt.Println("The Curated installer helper runs on Windows only.") }
