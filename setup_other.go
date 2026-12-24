//go:build !windows

package main

import "errors"

func changePath(add bool, dir string) error { return errors.New("only for Windows") }
