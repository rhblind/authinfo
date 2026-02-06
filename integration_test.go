package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Integration tests that test the full CLI functionality
func TestCLIIntegration(t *testing.T) {
	// Build the binary for testing
	binaryPath := buildTestBinary(t)
	defer os.Remove(binaryPath)

	// Create test files
	tempDir := t.TempDir()
	testFile := filepath.Join(tempDir, "test-authinfo")
	
	testContent := `machine github.com login testuser password "test password" port 443
machine api.service.com login apiuser password secretkey
default password fallback-pass`
	
	testContentNoDefault := `machine github.com login testuser password "test password" port 443
machine api.service.com login apiuser password secretkey`
	
	err := os.WriteFile(testFile, []byte(testContent), 0600)
	if err != nil {
		t.Fatal(err)
	}
	
	testFileNoDefault := filepath.Join(tempDir, "test-authinfo-no-default")
	err = os.WriteFile(testFileNoDefault, []byte(testContentNoDefault), 0600)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name           string
		args           []string
		expectedOutput string
		expectedError  string
		expectFailure  bool
	}{
		{
			name:           "help command",
			args:           []string{"-h"},
			expectedOutput: "Usage: authinfo <hostname>",
			expectFailure:  false,
		},
		{
			name:           "export format",
			args:           []string{"-f", testFile, "github.com"},
			expectedOutput: "export GITHUB_COM_USER=testuser",
			expectFailure:  false,
		},
		{
			name:           "single field extraction",
			args:           []string{"-f", testFile, "github.com", "-F", "password"},
			expectedOutput: "test password",
			expectFailure:  false,
		},
		{
			name:           "json format",
			args:           []string{"-f", testFile, "api.service.com", "-o", "json"},
			expectedOutput: `{"user":"apiuser","password":"secretkey","port":"","protocol":""}`,
			expectFailure:  false,
		},
		{
			name:           "fish-export format",
			args:           []string{"-f", testFile, "github.com", "-o", "fish-export"},
			expectedOutput: "set -gx GITHUB_COM_USER testuser",
			expectFailure:  false,
		},
		{
			name:           "raw format",
			args:           []string{"-f", testFile, "api.service.com", "-o", "raw"},
			expectedOutput: "user=apiuser password=secretkey port= protocol=",
			expectFailure:  false,
		},
		{
			name:           "default fallback",
			args:           []string{"-f", testFile, "nonexistent.com", "-F", "password"},
			expectedOutput: "fallback-pass",
			expectFailure:  false,
		},
		{
			name:          "no matching entries",
			args:          []string{"-f", testFileNoDefault, "notfound.com"},
			expectedError: "No matching entries found",
			expectFailure: true,
		},
		{
			name:          "missing hostname",
			args:          []string{"-f", testFile},
			expectedError: "hostname is required",
			expectFailure: true,
		},
		{
			name:          "missing file",
			args:          []string{"-f", "/nonexistent/file", "github.com"},
			expectedError: "specified file does not exist",
			expectFailure: true,
		},
		{
			name:           "custom prefix",
			args:           []string{"-f", testFile, "github.com", "-P", "CUSTOM"},
			expectedOutput: "export CUSTOM_USER=testuser",
			expectFailure:  false,
		},
		{
			name:          "debug output",
			args:          []string{"-f", testFile, "github.com", "-d"},
			expectedError: "Found 3 entries:",
			expectFailure: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.Command(binaryPath, tt.args...)
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr

			err := cmd.Run()
			
			if tt.expectFailure && err == nil {
				t.Errorf("Expected command to fail, but it succeeded")
				return
			}
			
			if !tt.expectFailure && err != nil {
				t.Errorf("Command failed unexpectedly: %v\nStderr: %s", err, stderr.String())
				return
			}

			output := stdout.String()
			errorOutput := stderr.String()

			if tt.expectedOutput != "" {
				if !strings.Contains(output, tt.expectedOutput) {
					t.Errorf("Expected output to contain %q, got %q", tt.expectedOutput, output)
				}
			}

			if tt.expectedError != "" {
				if !strings.Contains(errorOutput, tt.expectedError) {
					t.Errorf("Expected error to contain %q, got %q", tt.expectedError, errorOutput)
				}
			}
		})
	}
}

func TestCLIComplexScenarios(t *testing.T) {
	binaryPath := buildTestBinary(t)
	defer os.Remove(binaryPath)

	tempDir := t.TempDir()
	
	// Test with complex authinfo content
	complexFile := filepath.Join(tempDir, "complex-authinfo")
	complexContent := `# -*- epa-file-encrypt-to: ("test@example.com") -*-
# This is a comment
machine github.com login user1 password pass1 port 443 protocol https
machine github.com login user2 password pass2 port 22 protocol ssh
machine api.service.com login apiuser password "password with spaces"
machine quotes.example.com login user password "password with \"quotes\""
default password default-fallback`

	err := os.WriteFile(complexFile, []byte(complexContent), 0600)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name           string
		args           []string
		expectedOutput string
		description    string
	}{
		{
			name:           "multiple matches - first returned",
			args:           []string{"-f", complexFile, "github.com", "-F", "password"},
			expectedOutput: "pass1",
			description:    "Should return first match when multiple entries exist",
		},
		{
			name:           "user filtering",
			args:           []string{"-f", complexFile, "github.com", "-u", "user2", "-F", "password"},
			expectedOutput: "pass2",
			description:    "Should filter by user when specified",
		},
		{
			name:           "port filtering",
			args:           []string{"-f", complexFile, "github.com", "-p", "22", "-F", "login"},
			expectedOutput: "user2",
			description:    "Should filter by port when specified",
		},
		{
			name:           "quoted passwords",
			args:           []string{"-f", complexFile, "quotes.example.com", "-F", "password"},
			expectedOutput: `password with "quotes"`,
			description:    "Should handle quoted passwords with escaped quotes",
		},
		{
			name:           "emacs header ignored",
			args:           []string{"-f", complexFile, "api.service.com", "-F", "password"},
			expectedOutput: "password with spaces",
			description:    "Should ignore Emacs headers and comments",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.Command(binaryPath, tt.args...)
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr

			err := cmd.Run()
			if err != nil {
				t.Errorf("Command failed: %v\nStderr: %s", err, stderr.String())
				return
			}

			output := strings.TrimSpace(stdout.String())
			if output != tt.expectedOutput {
				t.Errorf("%s\nExpected: %q\nGot: %q", tt.description, tt.expectedOutput, output)
			}
		})
	}
}

func TestCLIShellEscaping(t *testing.T) {
	binaryPath := buildTestBinary(t)
	defer os.Remove(binaryPath)

	tempDir := t.TempDir()
	testFile := filepath.Join(tempDir, "escape-test")
	
	// Test various shell-problematic passwords
	testContent := `machine test1.com login user password "simple password"
machine test2.com login user password "password with $variables"
machine test3.com login user password "password with 'quotes'"
machine test4.com login user password "password with \"double quotes\""
machine test5.com login user password "password with spaces and !special characters"`

	err := os.WriteFile(testFile, []byte(testContent), 0600)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name           string
		hostname       string
		expectedEscape string
		description    string
	}{
		{
			name:           "simple password",
			hostname:       "test1.com",
			expectedEscape: "'simple password'",
			description:    "Simple passwords with spaces should be quoted",
		},
		{
			name:           "password with variables",
			hostname:       "test2.com",
			expectedEscape: "'password with $variables'",
			description:    "Passwords with $ should be single-quoted",
		},
		{
			name:           "password with single quotes",
			hostname:       "test3.com",
			expectedEscape: "'password with '\\''quotes'\\'''",
			description:    "Single quotes should be escaped properly",
		},
		{
			name:           "password with special chars",
			hostname:       "test5.com",
			expectedEscape: "'password with spaces and !special characters'",
			description:    "Special characters should be quoted",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.Command(binaryPath, "-f", testFile, tt.hostname)
			var stdout bytes.Buffer
			cmd.Stdout = &stdout

			err := cmd.Run()
			if err != nil {
				t.Errorf("Command failed: %v", err)
				return
			}

			output := stdout.String()
			if !strings.Contains(output, tt.expectedEscape) {
				t.Errorf("%s\nExpected output to contain: %s\nGot: %s", tt.description, tt.expectedEscape, output)
			}
		})
	}
}

func TestCLIFilePermissionWarnings(t *testing.T) {
	binaryPath := buildTestBinary(t)
	defer os.Remove(binaryPath)

	tempDir := t.TempDir()
	insecureFile := filepath.Join(tempDir, "insecure-authinfo")
	
	testContent := `machine test.com login user password secret`
	err := os.WriteFile(insecureFile, []byte(testContent), 0644) // Insecure permissions
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(binaryPath, "-f", insecureFile, "test.com")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()
	if err != nil {
		t.Errorf("Command failed: %v", err)
		return
	}

	errorOutput := stderr.String()
	if !strings.Contains(errorOutput, "readable by others") {
		t.Errorf("Expected permission warning, got: %s", errorOutput)
	}
	if !strings.Contains(errorOutput, "consider using 600") {
		t.Errorf("Expected permission advice, got: %s", errorOutput)
	}
}

// Helper function to build the test binary
func buildTestBinary(t *testing.T) string {
	binaryPath := filepath.Join(t.TempDir(), "authinfo-test")
	
	cmd := exec.Command("go", "build", "-o", binaryPath, ".")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Failed to build test binary: %v\nOutput: %s", err, output)
	}
	
	return binaryPath
}

// Test the CLI with evaluation in shell (more realistic test)
func TestCLIShellEvaluation(t *testing.T) {
	binaryPath := buildTestBinary(t)
	defer os.Remove(binaryPath)

	tempDir := t.TempDir()
	testFile := filepath.Join(tempDir, "eval-test")
	
	testContent := `machine github.com login testuser password testpass port 443`
	err := os.WriteFile(testFile, []byte(testContent), 0600)
	if err != nil {
		t.Fatal(err)
	}

	// Test that the output can be evaluated by a shell
	script := fmt.Sprintf(`
		eval "$(%s -f %s github.com)"
		echo "USER:$GITHUB_COM_USER"
		echo "PASSWORD:$GITHUB_COM_PASSWORD"
		echo "PORT:$GITHUB_COM_PORT"
	`, binaryPath, testFile)

	cmd := exec.Command("bash", "-c", script)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout

	err = cmd.Run()
	if err != nil {
		t.Errorf("Shell evaluation failed: %v", err)
		return
	}

	output := stdout.String()
	expectedLines := []string{
		"USER:testuser",
		"PASSWORD:testpass",
		"PORT:443",
	}

	for _, expected := range expectedLines {
		if !strings.Contains(output, expected) {
			t.Errorf("Expected shell output to contain %q, got:\n%s", expected, output)
		}
	}
}

// Test Fish shell format output with custom prefix
func TestCLIFishExportFormat(t *testing.T) {
	binaryPath := buildTestBinary(t)
	defer os.Remove(binaryPath)

	tempDir := t.TempDir()
	testFile := filepath.Join(tempDir, "fish-test")

	testContent := `machine github.com login testuser password "test password" port 443 protocol https
machine special.com login user password "password with 'quotes' and $vars"`

	err := os.WriteFile(testFile, []byte(testContent), 0600)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name          string
		args          []string
		expectedLines []string
		description   string
	}{
		{
			name: "fish export all fields",
			args: []string{"-f", testFile, "github.com", "-o", "fish-export"},
			expectedLines: []string{
				"set -gx GITHUB_COM_USER testuser",
				"set -gx GITHUB_COM_PASSWORD 'test password'",
				"set -gx GITHUB_COM_PORT 443",
				"set -gx GITHUB_COM_PROTOCOL https",
			},
			description: "Should produce Fish set -gx statements for all fields",
		},
		{
			name: "fish export with custom prefix",
			args: []string{"-f", testFile, "github.com", "-o", "fish-export", "-P", "GH"},
			expectedLines: []string{
				"set -gx GH_USER testuser",
				"set -gx GH_PASSWORD 'test password'",
			},
			description: "Should use custom prefix with Fish format",
		},
		{
			name: "fish export escapes special characters",
			args: []string{"-f", testFile, "special.com", "-o", "fish-export"},
			expectedLines: []string{
				"set -gx SPECIAL_COM_USER user",
				`set -gx SPECIAL_COM_PASSWORD 'password with '\''quotes'\'' and $vars'`,
			},
			description: "Should properly escape single quotes and special chars for Fish",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.Command(binaryPath, tt.args...)
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr

			err := cmd.Run()
			if err != nil {
				t.Errorf("Command failed: %v\nStderr: %s", err, stderr.String())
				return
			}

			output := stdout.String()
			for _, expected := range tt.expectedLines {
				if !strings.Contains(output, expected) {
					t.Errorf("%s\nExpected output to contain: %q\nGot:\n%s", tt.description, expected, output)
				}
			}
		})
	}
}

// Helper function to build binary for benchmarks
func buildBenchmarkBinary(b *testing.B) string {
	binaryPath := filepath.Join(b.TempDir(), "authinfo-bench")

	cmd := exec.Command("go", "build", "-o", binaryPath, ".")
	output, err := cmd.CombinedOutput()
	if err != nil {
		b.Fatalf("Failed to build benchmark binary: %v\nOutput: %s", err, output)
	}

	return binaryPath
}

// Benchmark integration tests
func BenchmarkCLIExecution(b *testing.B) {
	binaryPath := buildBenchmarkBinary(b)
	defer os.Remove(binaryPath)

	tempDir := os.TempDir()
	testFile := filepath.Join(tempDir, "bench-authinfo")
	
	testContent := `machine github.com login testuser password testpass port 443
machine api.service.com login apiuser password secretkey
default password fallback-pass`
	
	err := os.WriteFile(testFile, []byte(testContent), 0600)
	if err != nil {
		b.Fatal(err)
	}
	defer os.Remove(testFile)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cmd := exec.Command(binaryPath, "-f", testFile, "github.com", "-F", "password")
		_, err := cmd.Output()
		if err != nil {
			b.Fatal(err)
		}
	}
}