package main

import "strings"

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
