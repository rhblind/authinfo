package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Version information, set by build flags
var version = "dev"

type AuthEntry struct {
	Machine  string
	Login    string
	Password string
	Port     string
	Protocol string
}

type Config struct {
	Hostname  string
	Field     string
	File      string
	User      string
	Port      string
	Format    string
	Prefix    string
	ListFiles bool
	Debug     bool
}

func main() {
	config, err := parseArgs()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if config.ListFiles {
		listFiles()
		return
	}

	if config.Hostname == "" {
		fmt.Fprintf(os.Stderr, "Error: hostname is required\n")
		printUsage()
		os.Exit(1)
	}

	entries, err := readAuthFile(config.File)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading auth file: %v\n", err)
		os.Exit(1)
	}

	if config.Debug {
		fmt.Fprintf(os.Stderr, "Found %d entries:\n", len(entries))
		for i, entry := range entries {
			fmt.Fprintf(os.Stderr, "  %d. machine=%q login=%q port=%q protocol=%q\n", 
				i+1, entry.Machine, entry.Login, entry.Port, entry.Protocol)
		}
		fmt.Fprintf(os.Stderr, "Searching for hostname: %q\n", config.Hostname)
	}

	matches := findMatches(entries, config)
	if len(matches) == 0 {
		fmt.Fprintf(os.Stderr, "No matching entries found for %s\n", config.Hostname)
		if config.Debug {
			fmt.Fprintf(os.Stderr, "Available machines: ")
			for i, entry := range entries {
				if i > 0 {
					fmt.Fprintf(os.Stderr, ", ")
				}
				fmt.Fprintf(os.Stderr, "%q", entry.Machine)
			}
			fmt.Fprintf(os.Stderr, "\n")
		}
		os.Exit(1)
	}

	entry := matches[0] // Use first match

	if config.Field != "" {
		// Single field output
		printRaw(entry, config)
	} else {
		// Full output in specified format
		switch config.Format {
		case "export":
			printShellExports(entry, config, "export %s_%s=%s\n")
		case "fish-export":
			printShellExports(entry, config, "set -gx %s_%s %s\n")
		case "json":
			printJSON(entry)
		case "raw":
			printRaw(entry, config)
		default:
			printShellExports(entry, config, "export %s_%s=%s\n")
		}
	}
}

func parseArgs() (*Config, error) {
	config := &Config{
		Format: "export",
	}

	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--help" || arg == "-h":
			printUsage()
			os.Exit(0)
		case arg == "--list-files" || arg == "-l":
			config.ListFiles = true
		case arg == "--debug" || arg == "-d":
			config.Debug = true
		case arg == "--version" || arg == "-v":
			fmt.Printf("authinfo version %s\n", version)
			os.Exit(0)
		case (arg == "--field" || arg == "-F") && i+1 < len(args):
			i++
			config.Field = args[i]
		case (arg == "--file" || arg == "-f") && i+1 < len(args):
			i++
			config.File = args[i]
		case (arg == "--user" || arg == "-u") && i+1 < len(args):
			i++
			config.User = args[i]
		case (arg == "--port" || arg == "-p") && i+1 < len(args):
			i++
			config.Port = args[i]
		case (arg == "--format" || arg == "-o") && i+1 < len(args):
			i++
			config.Format = args[i]
		case (arg == "--prefix" || arg == "-P") && i+1 < len(args):
			i++
			config.Prefix = args[i]
		case !strings.HasPrefix(arg, "-"):
			if config.Hostname == "" {
				config.Hostname = arg
			}
		default:
			return nil, fmt.Errorf("unknown argument: %s", arg)
		}
	}

	return config, nil
}

func printUsage() {
	fmt.Printf(`Usage: authinfo <hostname> [options]

Options:
  -F, --field <name>     Output specific field (password, user, port, protocol)
  -f, --file <path>      Custom authinfo file path (auto-detects .gpg vs plain)
  -u, --user <username>  Match specific user
  -p, --port <port>      Match specific port
  -o, --format <style>   Output format: export|fish-export|json|raw (default: export)
  -P, --prefix <string>  Environment variable prefix (default: derived from hostname)
  -l, --list-files       Show search order and which files exist
  -d, --debug            Show debug information about parsed entries
  -v, --version          Show version information
  -h, --help             Show this help message

Examples:
  authinfo github.com                           # Export all fields as env vars
  authinfo api.service.com -F password          # Output just the password
  authinfo -f ~/.netrc github.com               # Use specific file
  eval $(authinfo github.com)                   # Load into shell environment
`)
}

func listFiles() {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting home directory: %v\n", err)
		return
	}

	candidates := []struct {
		path      string
		encrypted bool
		desc      string
	}{
		{filepath.Join(homeDir, ".authinfo.gpg"), true, "GPG encrypted authinfo (preferred)"},
		{filepath.Join(homeDir, ".authinfo"), false, "Plain text authinfo"},
		{filepath.Join(homeDir, ".netrc"), false, "Traditional netrc file"},
	}

	fmt.Println("Auth file search order:")
	for i, candidate := range candidates {
		exists := "✗"
		if fileExists(candidate.path) {
			exists = "✓"
		}
		fmt.Printf("%d. %s %s - %s\n", i+1, exists, candidate.path, candidate.desc)
	}
}

func findAuthFile(customPath string) (string, bool, error) {
	if customPath != "" {
		if !fileExists(customPath) {
			return "", false, fmt.Errorf("specified file does not exist: %s", customPath)
		}
		return customPath, strings.HasSuffix(customPath, ".gpg"), nil
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", false, fmt.Errorf("unable to get home directory: %v", err)
	}

	candidates := []struct {
		path      string
		encrypted bool
	}{
		{filepath.Join(homeDir, ".authinfo.gpg"), true},
		{filepath.Join(homeDir, ".authinfo"), false},
		{filepath.Join(homeDir, ".netrc"), false},
	}

	for _, candidate := range candidates {
		if fileExists(candidate.path) {
			return candidate.path, candidate.encrypted, nil
		}
	}

	return "", false, fmt.Errorf("no auth file found in standard locations")
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func readAuthFile(customPath string) ([]AuthEntry, error) {
	filePath, isEncrypted, err := findAuthFile(customPath)
	if err != nil {
		return nil, err
	}

	var content string
	if isEncrypted {
		content, err = decryptFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("failed to decrypt %s: %v", filePath, err)
		}
	} else {
		err = checkFilePermissions(filePath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: %v\n", err)
		}
		
		contentBytes, err := os.ReadFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("failed to read %s: %v", filePath, err)
		}
		content = string(contentBytes)
	}

	return parseNetrc(content), nil
}

func decryptFile(path string) (string, error) {
	cmd := exec.Command("gpg", "--decrypt", "--quiet", "--use-agent", path)
	
	// Connect to terminal for proper GPG agent interaction
	cmd.Stdin = os.Stdin
	cmd.Stderr = os.Stderr
	
	output, err := cmd.Output()
	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("gpg decryption failed with exit code %d", exitError.ExitCode())
		}
		return "", fmt.Errorf("gpg command failed: %v", err)
	}
	return string(output), nil
}

func checkFilePermissions(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}

	mode := info.Mode()
	if mode&0044 != 0 { // Check if readable by group or others
		return fmt.Errorf("file %s is readable by others (permissions: %o), consider using 600", path, mode&0777)
	}
	return nil
}

func parseNetrc(content string) []AuthEntry {
	var entries []AuthEntry
	var current AuthEntry

	scanner := bufio.NewScanner(strings.NewReader(content))
	scanner.Split(bufio.ScanWords)

	for scanner.Scan() {
		word := scanner.Text()
		
		// Skip comments and Emacs headers
		if strings.HasPrefix(word, "#") {
			// Skip rest of line by continuing to scan until we hit a word that would start a new line
			// This is a bit tricky with word-based scanning, but we'll skip tokens until we find
			// a keyword that starts a new entry
			continue
		}

		switch word {
		case "machine":
			// Save previous entry if it exists
			if current.Machine != "" {
				entries = append(entries, current)
			}
			// Start new entry
			current = AuthEntry{}
			if scanner.Scan() {
				current.Machine = scanner.Text()
			}
		case "login":
			if scanner.Scan() {
				current.Login = scanner.Text()
			}
		case "password":
			if scanner.Scan() {
				password := scanner.Text()
				// Handle quoted passwords
				if strings.HasPrefix(password, `"`) {
					if strings.HasSuffix(password, `"`) && len(password) > 1 {
						// Single quoted word
						current.Password = password[1 : len(password)-1]
					} else {
						// Multi-word quoted password
						var parts []string
						parts = append(parts, password[1:]) // Remove opening quote
						
						for scanner.Scan() {
							part := scanner.Text()
							if strings.HasSuffix(part, `"`) {
								parts = append(parts, part[:len(part)-1]) // Remove closing quote
								break
							}
							parts = append(parts, part)
						}
						current.Password = strings.Join(parts, " ")
					}
				} else {
					current.Password = password
				}
			}
		case "port":
			if scanner.Scan() {
				current.Port = scanner.Text()
			}
		case "protocol":
			if scanner.Scan() {
				current.Protocol = scanner.Text()
			}
		case "default":
			// Save previous entry if it exists
			if current.Machine != "" {
				entries = append(entries, current)
			}
			// Handle default entries - start new entry
			current = AuthEntry{Machine: "default"}
		}
	}

	// Add the last entry
	if current.Machine != "" {
		entries = append(entries, current)
	}

	return entries
}

func findMatches(entries []AuthEntry, config *Config) []AuthEntry {
	var exactMatches []AuthEntry
	var defaultMatches []AuthEntry

	for _, entry := range entries {
		// Check for exact machine/hostname match
		if entry.Machine == config.Hostname {
			// Check user match if specified
			if config.User != "" && entry.Login != config.User {
				continue
			}

			// Check port match if specified
			if config.Port != "" && entry.Port != config.Port {
				continue
			}

			exactMatches = append(exactMatches, entry)
		} else if entry.Machine == "default" {
			// Collect default entries as fallback
			defaultMatches = append(defaultMatches, entry)
		}
	}

	// Return exact matches if found, otherwise return default matches
	if len(exactMatches) > 0 {
		return exactMatches
	}
	return defaultMatches
}

func generatePrefix(hostname, customPrefix string) string {
	if customPrefix != "" {
		return customPrefix
	}

	// Convert hostname to uppercase snake case
	prefix := strings.ToUpper(hostname)
	prefix = strings.ReplaceAll(prefix, ".", "_")
	prefix = strings.ReplaceAll(prefix, "-", "_")

	return prefix
}

func printShellExports(entry AuthEntry, config *Config, format string) {
	prefix := generatePrefix(config.Hostname, config.Prefix)
	if entry.Login != "" {
		fmt.Printf(format, prefix, "USER", shellEscape(entry.Login))
	}
	if entry.Password != "" {
		fmt.Printf(format, prefix, "PASSWORD", shellEscape(entry.Password))
	}
	if entry.Port != "" {
		fmt.Printf(format, prefix, "PORT", shellEscape(entry.Port))
	}
	if entry.Protocol != "" {
		fmt.Printf(format, prefix, "PROTOCOL", shellEscape(entry.Protocol))
	}
}

func printJSON(entry AuthEntry) {
	fmt.Printf(`{"user":"%s","password":"%s","port":"%s","protocol":"%s"}`,
		jsonEscape(entry.Login),
		jsonEscape(entry.Password),
		jsonEscape(entry.Port),
		jsonEscape(entry.Protocol))
	fmt.Println()
}

func printRaw(entry AuthEntry, config *Config) {
	switch config.Field {
	case "user", "login":
		fmt.Println(entry.Login)
	case "password":
		fmt.Println(entry.Password)
	case "port":
		fmt.Println(entry.Port)
	case "protocol":
		fmt.Println(entry.Protocol)
	default:
		fmt.Printf("user=%s password=%s port=%s protocol=%s\n", 
			entry.Login, entry.Password, entry.Port, entry.Protocol)
	}
}

func shellEscape(s string) string {
	if s == "" {
		return "''"
	}

	// If string contains special characters, quote it with single quotes.
	// This works for bash, zsh, and fish shells. Single quotes preserve
	// literal values; to include a single quote, end the quoted section,
	// add an escaped quote, and reopen: 'foo'\''bar' -> foo'bar
	if strings.ContainsAny(s, " \t\n\r\"'\\$`!#(){}|&;<>*?~") {
		escaped := strings.ReplaceAll(s, `'`, `'\''`)
		return fmt.Sprintf("'%s'", escaped)
	}
	
	return s
}

func jsonEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	s = strings.ReplaceAll(s, "\r", `\r`)
	s = strings.ReplaceAll(s, "\t", `\t`)
	return s
}