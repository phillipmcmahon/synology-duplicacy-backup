package command

import "testing"

func TestRestoreBlankSelectionsAreNotFullRestores(t *testing.T) {
	for flag, action := range map[string]string{"--path": "run", "--path-prefix": "select"} {
		for _, blank := range []string{"", "  ", "\t\n"} {
			if _, err := parseRestoreFlags(action, []string{"--storage", "test", flag, blank, "music"}); err == nil {
				t.Fatalf("%s %q was accepted", flag, blank)
			}
		}
	}
	for _, name := range []string{"", "A Band With Spaces/Greatest Hits/*", " Folder/Title "} {
		args := []string{"--storage", "test", "--revision", "2", "--yes"}
		if name != "" {
			args = append(args, "--path", name)
		}
		req, err := parseRestoreFlags("run", append(args, "music"))
		if err != nil || req.RestorePath != name {
			t.Fatalf("path %q: %+v, %v", name, req, err)
		}
	}
}
