package main

import (
    "path/filepath"
    "strings"
)

// listFilesWrapper provides a convenient wrapper around the existing listFiles implementation
// with an option to include hidden files.
// includeHidden: when false, entries whose base name starts with a dot (e.g., .git, .env) are omitted.
// path: directory or file to list.
// recursive: whether to walk sub‑directories.
// limit: maximum number of entries (default 1000, max 10000).
// Returns the raw output from listFiles after optional filtering.
func listFilesWrapper(path string, recursive bool, limit int, includeHidden bool) (string, error) {
    // Prepare input for the existing listFiles function.
    input := listFilesInput{Path: path, Recursive: recursive, Limit: limit}
    output, err := listFiles(input)
    if err != nil {
        return "", err
    }
    // If hidden files are allowed, return as‑is.
    if includeHidden {
        return output.Text, nil
    }
    // Filter out hidden entries: each line is "path\ttype\tsize".
    filtered := []string{}
    for _, line := range strings.Split(output.Text, "\n") {
        if line == "" {
            continue
        }
        fields := strings.SplitN(line, "\t", 2)
        // fields[0] contains the full path.
        base := filepath.Base(fields[0])
        if strings.HasPrefix(base, ".") {
            continue // skip hidden
        }
        filtered = append(filtered, line)
    }
    return strings.Join(filtered, "\n"), nil
}
