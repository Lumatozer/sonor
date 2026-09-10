package main

import (
    _ "embed"
    "fmt"
    "os"
    "os/exec"
    "path/filepath"
)

//go:embed placeholders/sonor/types.go
var sonor_types_template string

//go:embed placeholders/sonor.go
var sonor_go_main_template string

//go:embed placeholders/sonor/indexes.go
var sonor_indexes_template string

func main() {
    if len(os.Args) == 1 {
        fmt.Println("run or build command expected")
        return
    }

    command := os.Args[1]
    root := "."

    if len(os.Args) > 2 {
        root = os.Args[2]
    }

    root, err := filepath.Abs(root)

    if err != nil {
        fmt.Println(err)
        return
    }

    switch command {
    case "build":
        err := BuildProject(root)

        if err != nil {
            fmt.Println(err)
            return
        }

        cmd := exec.Command("go", "build", "-o", "build", ".")
        cmd.Dir = root + "/.sonor"
        cmd.Stdin = os.Stdin
        cmd.Stdout = os.Stdout
        cmd.Stderr = os.Stderr

        if cmd.Run() == nil {
            b, err := os.ReadFile(root + "/.sonor/" + "build")

            if err == nil {
                os.WriteFile(root+"/build", b, 0644)

                cmd := exec.Command("chmod", "+x", "build")
                cmd.Dir = root
                cmd.Run()
            }
        }

    case "run":
        err := BuildProject(root)

        if err != nil {
            fmt.Println(err)
            return
        }

        cmd := exec.Command("go", "build", "-o", "build", ".")
        cmd.Dir = root + "/.sonor"
        cmd.Stdin = os.Stdin
        cmd.Stdout = os.Stdout
        cmd.Stderr = os.Stderr

        err = cmd.Run()

        if err != nil {
            fmt.Println("Unable to build golang project", err.Error())
            return
        }

        cmd = exec.Command(root + "/.sonor/" + "build")
        cmd.Dir = root
        cmd.Stdin = os.Stdin
        cmd.Stdout = os.Stdout
        cmd.Stderr = os.Stderr

        if err := cmd.Run(); err != nil {
            fmt.Println(err)
        }

    case "init":
        os.Mkdir(root+"/routes", 0755)
        os.Mkdir(root+"/sonor", 0755)
        os.WriteFile(root+"/sonor/types.go", []byte(sonor_types_template), 0644)
        os.WriteFile(root+"/sonor/indexes.go", []byte(sonor_indexes_template), 0644)
        os.WriteFile(root+"/sonor.go", []byte(sonor_go_main_template), 0644)

        cmd := exec.Command("go", "fmt", "./...")
        cmd.Dir = root
        cmd.Run()

    default:
        fmt.Println("Command `" + command + "` does not exist.")
        return
    }
}
