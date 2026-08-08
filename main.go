package main

import (
	"fmt"
	"os"
	"roderik/cmd"

	// Register macro handler via init()
	_ "roderik/internal/macro"
)

func main() {
	if err := cmd.RootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	if cmd.Interactive && cmd.StdinIsTerminal() && cmd.StdoutIsTerminal() {
		if err := cmd.RunREPL(); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	}
}
