package main

import (
	"fmt"
	"os"

	"SasaraTerm/connector"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Need URL")
		os.Exit(1)
	}

	uri := os.Args[1]

	target, err := connector.Parse(uri)
	if err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}

	switch target.Scheme {
	case "ssh":
		err = connector.ConnectSSH(target)
	case "telnet":
		err = connector.ConnectTelnet(target)
	default:
		fmt.Println("Unsupported protocol:", target.Scheme)
		os.Exit(1)
	}

	if err != nil {
		fmt.Println("Connection error:", err)
		os.Exit(1)
	}
}
