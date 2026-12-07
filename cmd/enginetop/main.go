package main

import (
	"fmt"
	"os"

	"github.com/UdayabaskarG/aitop/internal/app"
)

func main() {
	if err := app.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "aitop:", err)
		os.Exit(1)
	}
}
