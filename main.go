package main

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:generate bash scripts/zip_placeholders.sh

//go:embed cache/placeholders_sonor.zip
var placeholders_zip_bytes []byte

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
			project_init(root)

			err := BuildProject(root)

			if err != nil {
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
			project_init(root)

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
				fmt.Println("error: Unable to build golang project", err.Error())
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
			project_init(root)

		default:
			fmt.Println("Command `" + command + "` does not exist.")
			return
	}
}

func project_init(root string) {
	os.Mkdir(root+"/routes", 0755)

	os.RemoveAll(root + "/sonor")
	os.Mkdir(root+"/sonor", 0755)

	UnzipPlaceholders(placeholders_zip_bytes, root + "/sonor")

	bytes, _ := os.ReadFile(root + "/.gitignore")

	if !strings.Contains(string(bytes), ".sonor/") {
		f, _ := os.OpenFile(root + "/.gitignore", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)

		f.WriteString("\n.sonor/\n")
	}

	cmd := exec.Command("go", "mod", "tidy")
	cmd.Dir = root
	cmd.Run()

	cmd = exec.Command("go", "mod", "edit", "-require", "sonor@v0.0.0")
    cmd.Dir = root
    cmd.Run()

	cmd = exec.Command("go", "mod", "edit", "-replace", "sonor=./sonor")
	cmd.Dir = root
	cmd.Run()
}