package docs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"terralist/pkg/file"
)

// metadataFileName is the conventional name of the metadata file that ships
// alongside a module's Terraform code. Its contents are made available to the
// documentation template as a free-form map of key/value pairs.
const metadataFileName = "METADATA.yml"

// loadMetadata resolves the shallowest metadataFileName within the subtree
// rooted at rootRelativePath and decodes it into a free-form map of
// key/value strings. It returns a nil map (no error) when no metadata file is
// found. A malformed metadata file yields an error, which callers handle by
// falling back to the built-in template without metadata.
func loadMetadata(moduleFS *file.FS, rootRelativePath string) (map[string]string, error) {
	trimmed := strings.TrimRight(rootRelativePath, "/")
	if trimmed == "" || trimmed == "." {
		trimmed = "./"
	}

	var paths []string
	if err := moduleFS.Walk(trimmed, func(p string, fi fs.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if path.Base(p) == metadataFileName {
			paths = append(paths, p)
		}

		return nil
	}); err != nil {
		return nil, fmt.Errorf("could not search for %s: %w", metadataFileName, err)
	}

	if len(paths) == 0 {
		return nil, nil
	}

	// The shallowest occurrence wins, mirroring findTopLevelFile.
	slices.SortFunc(paths, func(lhs, rhs string) int {
		return strings.Count(lhs, "/") - strings.Count(rhs, "/")
	})

	mdFile, err := moduleFS.Open(paths[0])
	if err != nil {
		return nil, fmt.Errorf("could not open metadata file %q: %w", paths[0], err)
	}
	defer mdFile.Close()

	buf := new(bytes.Buffer)
	if _, err := io.Copy(buf, mdFile); err != nil {
		return nil, fmt.Errorf("could not read metadata file %q: %w", paths[0], err)
	}

	normalized, err := normalizeToUTF8(buf.Bytes())
	if err != nil {
		return nil, err
	}

	return decodeMetadata(normalized)
}

// decodeMetadata parses the YAML body of a metadata file into a map. Values of
// any type are stringified so templates can reference them uniformly.
func decodeMetadata(content string) (map[string]string, error) {
	var raw map[string]any
	if err := yaml.Unmarshal([]byte(content), &raw); err != nil {
		return nil, fmt.Errorf("could not parse metadata file as YAML: %w", err)
	}

	out := make(map[string]string, len(raw))
	for k, v := range raw {
		switch val := v.(type) {
		case string:
			out[k] = val
		case nil:
			out[k] = ""
		default:
			encoded, err := json.Marshal(val)
			if err != nil {
				return nil, fmt.Errorf("could not encode metadata value for %q: %w", k, err)
			}
			out[k] = string(encoded)
		}
	}

	return out, nil
}
