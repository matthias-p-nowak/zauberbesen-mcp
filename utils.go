package main

// listFilesWrapper provides a convenient wrapper around the existing listFiles implementation
// with an option to include hidden files.
// includeHidden: when false, entries whose base name starts with a dot (e.g., .git, .env) are omitted.
// path: directory or file to list.
// recursive: whether to walk sub‑directories.
// limit: maximum number of entries (default 1000, max 10000).
// Returns the raw output from listFiles after optional filtering.
func listFilesWrapper(path string, recursive bool, limit int, includeHidden bool) (string, error) {
    // Prepare input for the existing listFiles function.
    input := listFilesInput{Path: path, Recursive: recursive, Limit: limit, Hidden: includeHidden}
    output, err := listFiles(input)
    if err != nil {
        return "", err
    }
    // listFiles already excludes hidden entries when includeHidden is false.
    return output.Text, nil
}
