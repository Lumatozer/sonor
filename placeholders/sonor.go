package main

import (
    "fmt"
    "os"
)

func ServeSonorRoutes(host string, port int) error {
    fmt.Println("Please use sonor to run this project.")
    fmt.Println("If you don't have sonor installed. Please visit https://github.com/lumatozer/sonor.")
    os.Exit(1)
    return nil
}