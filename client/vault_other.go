//go:build !darwin || !cgo

package main

func systemVault() vault { return nil }
