//go:build linux || windows

package main

func ui(zh, en string) string {
	if chinese {
		return zh
	}
	return en
}
