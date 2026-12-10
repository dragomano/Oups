//go:build !windows

package main

import "errors"

func portableUpdateStartup() bool { return false }

func startPortableUpdate(string, string) error { return errors.New("portable updates require Windows") }
