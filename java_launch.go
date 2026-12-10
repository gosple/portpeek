package main

import (
	"path"
	"slices"
	"strings"
)

// Windows callers normalize separators to '/' first. Never clean away a
// parent component: traversing a symlink can make that select another JAR.
func relativeJavaJar(file string) bool {
	return !path.IsAbs(file) && !strings.ContainsAny(file, ":\\\x00") &&
		strings.EqualFold(path.Ext(file), ".jar") && !slices.Contains(strings.Split(file, "/"), "..")
}

// The JVM stops parsing launcher options at the main class. A later "-jar"
// belongs to the application and cannot identify the listening process's JAR.
func javaJarArgs(args []string) []string {
	for i, arg := range args {
		switch {
		case arg == "-jar":
			return args[i+1:]
		case strings.HasPrefix(arg, "-D"), strings.HasPrefix(arg, "-X"),
			arg == "-ea", arg == "-da", arg == "-server", arg == "-client":
			// These JVM options have no separate operand.
		default:
			return nil
		}
	}
	return nil
}
