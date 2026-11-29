//go:build windows

package main

func diskUsage(path string) (free, size int64) { return 0, 0 }
