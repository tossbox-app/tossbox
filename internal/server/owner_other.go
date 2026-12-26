//go:build !unix

package server

func matchOwner(ref string, paths ...string) {}
