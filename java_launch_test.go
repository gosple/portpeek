package main

import "testing"

func TestRelativeJavaJar(t *testing.T) {
	for _, file := range []string{"app.jar", "./app.JAR", ".local/run/demo-server.jar", "子项目/build/my app.jar"} {
		if !relativeJavaJar(file) {
			t.Errorf("rejected relative JAR %q", file)
		}
	}
	for _, file := range []string{"", "app.zip", "app.jar/", "app.jar/data", "/app.jar", "//host/share/app.jar",
		"C:/app.jar", "C:app.jar", `\app.jar`, "a.jar:other.jar", "a\x00b.jar", "../app.jar", "a/../b.jar"} {
		if relativeJavaJar(file) {
			t.Errorf("accepted %q as a relative JAR", file)
		}
	}
}
