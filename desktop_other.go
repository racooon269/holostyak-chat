//go:build !windows

package main

import (
	"context"
	"fmt"
)

func showError(s string)    { fmt.Println(s) }
func openWindow(url string) { fmt.Println(url) }
func runWindow(ctx context.Context, site string, quit context.CancelFunc) {
	openWindow(site)
	<-ctx.Done()
}
