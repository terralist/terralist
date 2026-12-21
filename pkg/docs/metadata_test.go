package docs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"terralist/pkg/file"
)

func TestLoadMetadata(t *testing.T) {
	testData := []struct {
		title        string
		fs           *file.FS
		relativePath string
		expected     map[string]string
		shouldError  bool
	}{
		{
			title:        "No metadata file",
			fs:           file.MustNewFS([]file.File{file.NewInMemoryFile("main.tf", []byte(`variable "test" {}`))}),
			relativePath: "",
			expected:     nil,
		},
		{
			title: "Valid metadata at root",
			fs: file.MustNewFS([]file.File{
				file.NewInMemoryFile("main.tf", []byte(`variable "test" {}`)),
				file.NewInMemoryFile("METADATA.yml", []byte("repository: https://github.com/foo/bar\ngithub: https://github.com/foo/bar/tree/main\n")),
			}),
			relativePath: "",
			expected: map[string]string{
				"repository": "https://github.com/foo/bar",
				"github":     "https://github.com/foo/bar/tree/main",
			},
		},
		{
			title: "Shallowest metadata wins over nested",
			fs: file.MustNewFS([]file.File{
				file.NewInMemoryFile("METADATA.yml", []byte("version: 1\n")),
				file.NewInMemoryFile("sub/METADATA.yml", []byte("version: 2\n")),
			}),
			relativePath: "",
			expected:     map[string]string{"version": "1"},
		},
		{
			title: "Metadata with non-string values are stringified",
			fs: file.MustNewFS([]file.File{
				file.NewInMemoryFile("METADATA.yml", []byte("name: my-module\nversion: 3\nnested: {\n  key: value\n}\n")),
			}),
			relativePath: "",
			expected: map[string]string{
				"name":    "my-module",
				"version": "3",
				"nested":  "{\"key\":\"value\"}",
			},
		},
		{
			title: "Malformed YAML errors",
			fs: file.MustNewFS([]file.File{
				file.NewInMemoryFile("METADATA.yml", []byte(":\n\tinvalid: [unterminated")),
			}),
			relativePath: "",
			shouldError:  true,
		},
		{
			title: "Metadata in a submodule path",
			fs: file.MustNewFS([]file.File{
				file.NewInMemoryFile("METADATA.yml", []byte("repository: root\n")),
				file.NewInMemoryFile("sub/METADATA.yml", []byte("repository: submodule\n")),
			}),
			relativePath: "sub",
			expected:     map[string]string{"repository": "submodule"},
		},
	}

	for i, test := range testData {
		result, err := loadMetadata(test.fs, test.relativePath)

		if err != nil && !test.shouldError {
			t.Fatalf("#%d (%v): expected result, but got error: %v", i, test.title, err)
		}

		if err == nil && test.shouldError {
			t.Fatalf("#%d (%v): expected error, but got result: %v", i, test.title, result)
		}

		if !test.shouldError && result != test.expected {
			t.Fatalf("#%d (%v): expected %v, but got %v", i, test.title, test.expected, result)
		}
	}
}

func TestGetModuleDocumentationMetadata(t *testing.T) {
	// With no override template configured, metadata is loaded but the default
	// template ignores it, so behaviour must remain unchanged.
	fs := file.MustNewFS([]file.File{
		file.NewInMemoryFile("main.tf", []byte(`
			variable "test" {}
			`)),
		file.NewInMemoryFile("METADATA.yml", []byte("repository: https://github.com/foo/bar\n")),
	})
	result, err := GetModuleDocumentation(fs, "")
	if err != nil {
		t.Fatalf("expected result, but got error: %v", err)
	}

	if !strings.Contains(result, "# Module `.`") {
		t.Fatalf("default render should be unchanged, got: %v", result)
	}
}

func TestGetModuleDocumentationMalformedMetadataFailsOpen(t *testing.T) {
	// Malformed YAML must not break rendering: the service should fall back to
	// the default template and still produce valid documentation.
	fs := file.MustNewFS([]file.File{
		file.NewInMemoryFile("main.tf", []byte(`
			variable "test" {}
			`)),
		file.NewInMemoryFile("METADATA.yml", []byte(":\n\tinvalid: [unterminated")),
	})

	result, err := GetModuleDocumentation(fs, "")
	if err != nil {
		t.Fatalf("malformed metadata must fail open, but got error: %v", err)
	}

	if !strings.Contains(result, "# Module `.`") {
		t.Fatalf("expected default render, got: %v", result)
	}
}

func TestGetModuleDocumentationOverrideTemplate(t *testing.T) {
	// Write an override template that references the loaded metadata.
	dir := t.TempDir()
	tmplPath := filepath.Join(dir, "override.txt")
	tmplContent := `# Module {{ tt .Path }}

## Source
Repository: {{ .Metadata.repository }}
Github: {{ .Metadata.github }}
`
	if err := os.WriteFile(tmplPath, []byte(tmplContent), 0o644); err != nil {
		t.Fatalf("could not write override template: %v", err)
	}

	t.Setenv(EnvDocsTemplatePath, tmplPath)

	fs := file.MustNewFS([]file.File{
		file.NewInMemoryFile("main.tf", []byte(`
			variable "test" {}
			`)),
		file.NewInMemoryFile("METADATA.yml", []byte("repository: https://github.com/foo/bar\ngithub: https://github.com/foo/bar/tree/main\n")),
	})

	result, err := GetModuleDocumentation(fs, "")
	if err != nil {
		t.Fatalf("expected result, but got error: %v", err)
	}

	if !strings.Contains(result, "Repository: https://github.com/foo/bar") {
		t.Fatalf("override template should surface metadata, got: %v", result)
	}

	if !strings.Contains(result, "Github: https://github.com/foo/bar/tree/main") {
		t.Fatalf("override template should surface github metadata, got: %v", result)
	}
}

func TestGetModuleDocumentationOverrideTemplateMissingPath(t *testing.T) {
	// An override path that does not exist must fail open.
	t.Setenv(EnvDocsTemplatePath, filepath.Join(t.TempDir(), "does-not-exist.txt"))

	fs := file.MustNewFS([]file.File{
		file.NewInMemoryFile("main.tf", []byte(`
			variable "test" {}
			`)),
	})

	result, err := GetModuleDocumentation(fs, "")
	if err != nil {
		t.Fatalf("missing override path must fail open, but got error: %v", err)
	}

	if !strings.Contains(result, "# Module `.`") {
		t.Fatalf("expected default render, got: %v", result)
	}
}
