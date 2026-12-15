package main

import (
	"fmt"
	"os"

	"github.com/joshan-kana/vela/apps/tui/config"
)

func main() {
	schema, err := config.SettingsSchema()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(schema))
}
