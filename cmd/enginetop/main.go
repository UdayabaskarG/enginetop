package main

import (
	"fmt"
	"os"

	"github.com/UdayabaskarG/enginetop/internal/app"
)

func main() {
	if err := app.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "enginetop:", err)
		os.Exit(1)
	}
}
