//go:build !windows

package main

import "errors"

func runAsService(config) (bool, error) { return false, nil }

func serviceControl(string) error {
	return errors.New("service control is Windows-only; on Linux use the systemd unit in deploy/print-agent")
}
