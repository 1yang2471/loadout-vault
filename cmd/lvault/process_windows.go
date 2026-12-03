//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"strings"
)

// checkClientClosed refuses to write while any League process is running.
func checkClientClosed() error {
	for _, name := range []string{"LeagueClientUx.exe", "LeagueClient.exe", "League of Legends.exe"} {
		out, err := exec.Command("tasklist", "/NH", "/FI", "IMAGENAME eq "+name).Output()
		if err != nil {
			continue
		}
		if strings.Contains(strings.ToLower(string(out)), strings.ToLower(name)) {
			return fmt.Errorf("%s is running; close the client and try again", name)
		}
	}
	return nil
}
