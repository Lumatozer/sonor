package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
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

		case "run":
			err := BuildProject(root)

			if err != nil {
				fmt.Println(err)
				return
			}

			cmd := exec.Command("go", "run", ".")
			cmd.Dir = root + "/.sonor"
			cmd.Stdin = os.Stdin
            cmd.Stdout = os.Stdout
            cmd.Stderr = os.Stderr
			cmd.Run()

		case "init":
			sonor_template := "package main\n\nfunc ServeSonorRoutes(host string, port int) error {\n    return nil\n}"
			os.Mkdir(root + "/routes", 0755)
			os.WriteFile(root + "/sonor.go", []byte(sonor_template), 0644)

		default:
			fmt.Println("Command `"+command+"` does not exist.")
			return
	}
}
