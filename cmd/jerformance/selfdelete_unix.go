// Jerformance. Created by Erdem Koçak, Weberd Agency, weberd.net. MIT License.

//go:build !windows

package main

import "os"

func removeRunning(bin string) error { return os.Remove(bin) }
