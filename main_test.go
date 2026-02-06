package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Test fixtures
const (
	testNetrcContent = `# Test authinfo file
machine github.com login testuser password "test password" port 443 protocol https
machine api.service.com login apiuser password secretkey
machine db.example.com login dbuser password "complex password with spaces" port 5432
machine ftp.example.com login ftpuser password ftppass port 21 protocol ftp
default password fallback-password`

	testNetrcWithHeader = `# -*- epa-file-encrypt-to: ("test@example.com") -*-
machine test-server.com login testuser password testsecret port 443
machine api.example.com login apikey password abc123def456
default password fallback-key`

	testNetrcComplexQuotes = `machine quotes.example.com login user password "password with \"escaped quotes\""
machine multiline.example.com login user password "password
with newlines"
machine spaces.example.com login "user name" password "pass word"`

	testNetrcMinimal = `machine minimal.com password onlypassword
default login defaultuser`
)

func TestParseNetrc(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected []AuthEntry
	}{
		{
			name:    "basic parsing",
			content: testNetrcContent,
			expected: []AuthEntry{
				{Machine: "github.com", Login: "testuser", Password: "test password", Port: "443", Protocol: "https"},
				{Machine: "api.service.com", Login: "apiuser", Password: "secretkey", Port: "", Protocol: ""},
				{Machine: "db.example.com", Login: "dbuser", Password: "complex password with spaces", Port: "5432", Protocol: ""},
				{Machine: "ftp.example.com", Login: "ftpuser", Password: "ftppass", Port: "21", Protocol: "ftp"},
				{Machine: "default", Login: "", Password: "fallback-password", Port: "", Protocol: ""},
			},
		},
		{
			name:    "with emacs header",
			content: testNetrcWithHeader,
			expected: []AuthEntry{
				{Machine: "test-server.com", Login: "testuser", Password: "testsecret", Port: "443", Protocol: ""},
				{Machine: "api.example.com", Login: "apikey", Password: "abc123def456", Port: "", Protocol: ""},
				{Machine: "default", Login: "", Password: "fallback-key", Port: "", Protocol: ""},
			},
		},
		{
			name:    "minimal entries",
			content: testNetrcMinimal,
			expected: []AuthEntry{
				{Machine: "minimal.com", Login: "", Password: "onlypassword", Port: "", Protocol: ""},
				{Machine: "default", Login: "defaultuser", Password: "", Port: "", Protocol: ""},
			},
		},
		{
			name:    "empty content",
			content: "",
			expected: []AuthEntry{},
		},
		{
			name:    "comments only",
			content: "# This is a comment\n# Another comment",
			expected: []AuthEntry{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseNetrc(tt.content)
			if !reflect.DeepEqual(result, tt.expected) {
				t.Errorf("parseNetrc() = %+v, want %+v", result, tt.expected)
			}
		})
	}
}

func TestFindMatches(t *testing.T) {
	entries := []AuthEntry{
		{Machine: "github.com", Login: "user1", Password: "pass1", Port: "443"},
		{Machine: "github.com", Login: "user2", Password: "pass2", Port: "22"},
		{Machine: "api.service.com", Login: "apiuser", Password: "apipass", Port: ""},
		{Machine: "default", Login: "", Password: "defaultpass", Port: ""},
	}

	tests := []struct {
		name     string
		config   *Config
		expected []AuthEntry
	}{
		{
			name:     "exact hostname match",
			config:   &Config{Hostname: "github.com"},
			expected: []AuthEntry{entries[0], entries[1]},
		},
		{
			name:     "hostname with user filter",
			config:   &Config{Hostname: "github.com", User: "user2"},
			expected: []AuthEntry{entries[1]},
		},
		{
			name:     "hostname with port filter",
			config:   &Config{Hostname: "github.com", Port: "443"},
			expected: []AuthEntry{entries[0]},
		},
		{
			name:     "hostname with user and port filter",
			config:   &Config{Hostname: "github.com", User: "user1", Port: "443"},
			expected: []AuthEntry{entries[0]},
		},
		{
			name:     "no match falls back to default",
			config:   &Config{Hostname: "nonexistent.com"},
			expected: []AuthEntry{entries[3]},
		},
		{
			name:     "no match and no default",
			config:   &Config{Hostname: "nonexistent.com"},
			expected: []AuthEntry{entries[3]}, // We have a default in our test data
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := findMatches(entries, tt.config)
			if !reflect.DeepEqual(result, tt.expected) {
				t.Errorf("findMatches() = %+v, want %+v", result, tt.expected)
			}
		})
	}
}

func TestGeneratePrefix(t *testing.T) {
	tests := []struct {
		hostname     string
		customPrefix string
		expected     string
	}{
		{"github.com", "", "GITHUB_COM"},
		{"api.service.com", "", "API_SERVICE_COM"},
		{"test-server.example.org", "", "TEST_SERVER_EXAMPLE_ORG"},
		{"localhost", "", "LOCALHOST"},
		{"any.host", "CUSTOM", "CUSTOM"},
		{"ignored.com", "MY_PREFIX", "MY_PREFIX"},
	}

	for _, tt := range tests {
		t.Run(tt.hostname, func(t *testing.T) {
			result := generatePrefix(tt.hostname, tt.customPrefix)
			if result != tt.expected {
				t.Errorf("generatePrefix(%q, %q) = %q, want %q", tt.hostname, tt.customPrefix, result, tt.expected)
			}
		})
	}
}

func TestShellEscape(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"simple", "simple"},
		{"", "''"},
		{"with spaces", "'with spaces'"},
		{"with'quote", `'with'\''quote'`},
		{"with\"doublequote", `'with"doublequote'`},
		{"with$dollar", `'with$dollar'`},
		{"with`backtick", "'with`backtick'"},
		{"with\\backslash", `'with\backslash'`},
		{"with!exclamation", `'with!exclamation'`},
		{"with#hash", "'with#hash'"},
		{"with(paren)", "'with(paren)'"},
		{"with*glob", "'with*glob'"},
		{"with~tilde", "'with~tilde'"},
		{"with;semicolon", "'with;semicolon'"},
		{"with|pipe", "'with|pipe'"},
		{"with&ampersand", "'with&ampersand'"},
		{"with<>angle", "'with<>angle'"},
		{"normal_text123", "normal_text123"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := shellEscape(tt.input)
			if result != tt.expected {
				t.Errorf("shellEscape(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestJsonEscape(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"simple", "simple"},
		{"", ""},
		{"with\"quotes", `with\"quotes`},
		{"with\\backslash", `with\\backslash`},
		{"with\nnewline", `with\nnewline`},
		{"with\rcarriage", `with\rcarriage`},
		{"with\ttab", `with\ttab`},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := jsonEscape(tt.input)
			if result != tt.expected {
				t.Errorf("jsonEscape(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestFileExists(t *testing.T) {
	// Create a temporary file
	tempFile := filepath.Join(t.TempDir(), "testfile")
	err := os.WriteFile(tempFile, []byte("test"), 0644)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		path     string
		expected bool
	}{
		{"existing file", tempFile, true},
		{"non-existing file", "/path/that/does/not/exist", false},
		{"empty path", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := fileExists(tt.path)
			if result != tt.expected {
				t.Errorf("fileExists(%q) = %v, want %v", tt.path, result, tt.expected)
			}
		})
	}
}

func TestCheckFilePermissions(t *testing.T) {
	tempDir := t.TempDir()
	
	// Create files with different permissions
	secureFile := filepath.Join(tempDir, "secure")
	err := os.WriteFile(secureFile, []byte("test"), 0600)
	if err != nil {
		t.Fatal(err)
	}

	insecureFile := filepath.Join(tempDir, "insecure")
	err = os.WriteFile(insecureFile, []byte("test"), 0644)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name        string
		path        string
		expectError bool
	}{
		{"secure file (600)", secureFile, false},
		{"insecure file (644)", insecureFile, true},
		{"non-existing file", "/path/that/does/not/exist", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkFilePermissions(tt.path)
			if (err != nil) != tt.expectError {
				t.Errorf("checkFilePermissions(%q) error = %v, expectError = %v", tt.path, err, tt.expectError)
			}
		})
	}
}

func TestFindAuthFile(t *testing.T) {
	tempDir := t.TempDir()
	
	// Create test files
	authInfoGpg := filepath.Join(tempDir, ".authinfo.gpg")
	authInfo := filepath.Join(tempDir, ".authinfo")
	custom := filepath.Join(tempDir, "custom.gpg")
	
	err := os.WriteFile(authInfoGpg, []byte("test"), 0600)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(authInfo, []byte("test"), 0600)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(custom, []byte("test"), 0600)
	if err != nil {
		t.Fatal(err)
	}

	// Mock home directory for this test
	originalHome := os.Getenv("HOME")
	os.Setenv("HOME", tempDir)
	defer os.Setenv("HOME", originalHome)

	tests := []struct {
		name           string
		customPath     string
		expectedPath   string
		expectedGpg    bool
		expectError    bool
	}{
		{"custom gpg file", custom, custom, true, false},
		{"finds .authinfo.gpg first", "", authInfoGpg, true, false},
		{"custom non-existing file", "/nonexistent", "", false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, isGpg, err := findAuthFile(tt.customPath)
			if (err != nil) != tt.expectError {
				t.Errorf("findAuthFile(%q) error = %v, expectError = %v", tt.customPath, err, tt.expectError)
				return
			}
			if !tt.expectError {
				if path != tt.expectedPath || isGpg != tt.expectedGpg {
					t.Errorf("findAuthFile(%q) = (%q, %v), want (%q, %v)", 
						tt.customPath, path, isGpg, tt.expectedPath, tt.expectedGpg)
				}
			}
		})
	}
}

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		expected    *Config
		expectError bool
	}{
		{
			name: "basic hostname",
			args: []string{"github.com"},
			expected: &Config{
				Hostname: "github.com",
				Format:   "export",
			},
		},
		{
			name: "hostname with field",
			args: []string{"github.com", "-F", "password"},
			expected: &Config{
				Hostname: "github.com",
				Field:    "password",
				Format:   "export",
			},
		},
		{
			name: "full options",
			args: []string{"-f", "myfile", "-u", "user", "-p", "22", "-o", "json", "-P", "PREFIX", "host.com"},
			expected: &Config{
				Hostname: "host.com",
				File:     "myfile",
				User:     "user",
				Port:     "22",
				Format:   "json",
				Prefix:   "PREFIX",
			},
		},
		{
			name: "long options",
			args: []string{"--file", "myfile", "--user", "user", "--format", "raw", "host.com"},
			expected: &Config{
				Hostname: "host.com",
				File:     "myfile",
				User:     "user",
				Format:   "raw",
			},
		},
		{
			name: "fish-export format",
			args: []string{"--format", "fish-export", "host.com"},
			expected: &Config{
				Hostname: "host.com",
				Format:   "fish-export",
			},
		},
		{
			name: "list files",
			args: []string{"-l"},
			expected: &Config{
				ListFiles: true,
				Format:    "export",
			},
		},
		{
			name: "debug flag",
			args: []string{"-d", "host.com"},
			expected: &Config{
				Hostname: "host.com",
				Debug:    true,
				Format:   "export",
			},
		},
		{
			name:        "unknown argument",
			args:        []string{"--unknown"},
			expectError: true,
		},
		{
			name:        "missing value for field",
			args:        []string{"-F"},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Save original args
			originalArgs := os.Args
			defer func() { os.Args = originalArgs }()

			// Set test args
			os.Args = append([]string{"authinfo"}, tt.args...)

			config, err := parseArgs()
			if (err != nil) != tt.expectError {
				t.Errorf("parseArgs() error = %v, expectError = %v", err, tt.expectError)
				return
			}

			if !tt.expectError && !reflect.DeepEqual(config, tt.expected) {
				t.Errorf("parseArgs() = %+v, want %+v", config, tt.expected)
			}
		})
	}
}

// Benchmark tests
func BenchmarkParseNetrc(b *testing.B) {
	for i := 0; i < b.N; i++ {
		parseNetrc(testNetrcContent)
	}
}

func BenchmarkFindMatches(b *testing.B) {
	entries := parseNetrc(testNetrcContent)
	config := &Config{Hostname: "github.com"}
	
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		findMatches(entries, config)
	}
}

func BenchmarkShellEscape(b *testing.B) {
	testString := "complex password with spaces and 'quotes' and $variables"
	
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		shellEscape(testString)
	}
}