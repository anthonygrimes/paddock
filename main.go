// The paddock command runs projects in Lima VMs, away from the host.
package main

import (
	"os"

	"github.com/anthonygrimes/paddock/cmd"
)

func main() {
	os.Exit(cmd.Execute())
}
