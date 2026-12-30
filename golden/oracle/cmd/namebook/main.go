// namebook is the command-line entry point of the v4.y engine.
package main

import (
	"fmt"
	"os"

	"github.com/babyname/fate/v4/golden/oracle/gateway/cli"
)

func main() {
	if err := cli.Execute(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
