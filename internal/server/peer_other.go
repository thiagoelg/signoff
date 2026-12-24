//go:build !linux

package server

import "net/http"

func fromSameUser(*http.Request) bool { return true }
