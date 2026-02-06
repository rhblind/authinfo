# Authinfo

A command-line tool that bridges the gap between secure credential storage and everyday development workflows. Authinfo reads your GPG-encrypted (or plain text) credential files and makes them available as environment variables, so you never have to hardcode API keys or passwords in your scripts again.

Think of it as a secure way to do `MY_API_KEY=$(authinfo api.service.com --field password)` and get your credentials loaded seamlessly into your shell environment.

## Why Authinfo?

Many developers already use `.authinfo.gpg` files with Emacs for managing credentials securely. This tool extends that pattern to any command-line workflow, letting you:

- Keep credentials encrypted at rest using GPG
- Load them into environment variables on demand
- Never store plaintext passwords in config files or scripts
- Use the same credential store across different tools and environments

The tool respects your existing GPG agent cache, so you only enter your passphrase when necessary, and it follows the same file format and search patterns that Emacs users already know.

## Quick Start

Install authinfo and set up a simple credential:

```bash
# Create your first authinfo entry
echo 'machine api.github.com login myusername password ghp_mytoken123' >> ~/.authinfo
chmod 600 ~/.authinfo

# Use it in your scripts (bash/zsh)
eval $(authinfo api.github.com)
curl -H "Authorization: token $API_GITHUB_COM_PASSWORD" https://api.github.com/user

# Or in Fish shell
authinfo api.github.com --format fish-export | source
curl -H "Authorization: token $API_GITHUB_COM_PASSWORD" https://api.github.com/user
```

For better security, encrypt your credentials:

```bash
# Encrypt your authinfo file
gpg --symmetric --cipher-algo AES256 --output ~/.authinfo.gpg ~/.authinfo
rm ~/.authinfo

# Use it the same way - authinfo will decrypt automatically
MY_TOKEN=$(authinfo api.github.com --field password)
```

## Common Use Cases

**Loading database credentials:**
```bash
eval $(authinfo db.production.com)
psql postgresql://$DB_PRODUCTION_COM_USER:$DB_PRODUCTION_COM_PASSWORD@$DB_PRODUCTION_COM_HOST/mydb
```

**Setting up Docker registry access:**
```bash
eval $(authinfo registry.company.com)
docker login -u $REGISTRY_COMPANY_COM_USER -p $REGISTRY_COMPANY_COM_PASSWORD registry.company.com
```

**Quick API key extraction:**
```bash
SLACK_TOKEN=$(authinfo slack.company.com -F password)
curl -H "Authorization: Bearer $SLACK_TOKEN" https://slack.com/api/users.list
```

**Shell function for common services:**
```bash
github_auth() {
    eval $(authinfo github.com)
    echo "Ready to use GitHub as $GITHUB_COM_USER"
}
```

The tool automatically converts hostnames to environment variable prefixes, so `api.service.com` becomes `API_SERVICE_COM_USER` and `API_SERVICE_COM_PASSWORD`.

## File Format

Authinfo uses the standard netrc format that many tools already understand:

```
machine github.com login myusername password mytoken port 443 protocol https
machine api.service.com login apikey password "secret key with spaces"
machine db.prod.com login dbuser password dbpass port 5432
default password fallback-secret
```

Each line defines credentials for a specific machine (hostname). The `default` entry provides fallback credentials when no exact match is found. Passwords with spaces or special characters can be quoted.

The tool searches for credentials in this order:
1. `~/.authinfo.gpg` (GPG encrypted - recommended)
2. `~/.authinfo` (plain text)
3. `~/.netrc` (traditional location)

Use `authinfo --list-files` to see which files exist on your system.

## Command Line Usage

Basic syntax: `authinfo <hostname> [options]`

**Get all credentials as environment exports:**
```bash
authinfo github.com
# Output: export GITHUB_COM_USER=myuser
#         export GITHUB_COM_PASSWORD=mytoken
```

**Extract just one field:**
```bash
authinfo api.service.com --field password
# Output: secret123
```

**Use with a specific user or port:**
```bash
authinfo github.com --user workaccount
authinfo database.com --port 5432
```

**Different output formats:**
```bash
authinfo github.com --format fish-export
# Output: set -gx GITHUB_COM_USER myuser
#         set -gx GITHUB_COM_PASSWORD mytoken

authinfo github.com --format json
# Output: {"user":"myuser","password":"mytoken","port":"443","protocol":"https"}

authinfo github.com --format raw
# Output: user=myuser password=mytoken port=443 protocol=https
```

**Custom environment variable prefix:**
```bash
authinfo github.com --prefix GH
# Output: export GH_USER=myuser
#         export GH_PASSWORD=mytoken
```

**Debug what's in your files:**
```bash
authinfo github.com --debug
# Shows all parsed entries and explains why matches were or weren't found
```

Short options are available for common flags: `-f` for `--file`, `-F` for `--field`, `-o` for `--format`, etc. Use `authinfo --help` for the complete list.

## Security Features

When you use `.authinfo.gpg` files, authinfo integrates with your existing GPG setup:

- **Agent Cache**: Uses your GPG agent's cache, so you only enter your passphrase when needed
- **Standard Tools**: Works with any GPG key setup (hardware tokens, smart cards, etc.)
- **No Plaintext**: Credentials are never written to disk in plaintext
- **Permission Checks**: Warns if plain text files have overly permissive permissions

For plain text files, authinfo will warn you if the file is readable by other users and suggest using `chmod 600` to secure it.

## Installation and Building

**From source:**
```bash
git clone https://github.com/yourusername/authinfo
cd authinfo
make build-local
sudo cp authinfo /usr/local/bin/
```

**Cross-platform builds:**
```bash
make build-all  # Creates binaries for Linux, macOS, and Windows
```

**Development:**
```bash
make test-all   # Run comprehensive test suite
make test-basic # Quick functionality test
```

The project includes extensive tests covering edge cases, cross-platform compatibility, and integration scenarios. Test files use the password `testpassword` for GPG-encrypted examples.

## Available Options

```
authinfo <hostname> [options]

  -F, --field <name>     Output specific field (password, user, port, protocol)
  -f, --file <path>      Custom authinfo file path (auto-detects .gpg vs plain)
  -u, --user <username>  Match specific user
  -p, --port <port>      Match specific port
  -o, --format <style>   Output format: export|fish-export|json|raw (default: export)
  -P, --prefix <string>  Environment variable prefix (default: derived from hostname)
  -l, --list-files       Show search order and which files exist
  -d, --debug            Show debug information about parsed entries
  -v, --version          Show version information
  -h, --help             Show help message
```

## Troubleshooting

**"No matching entries found":** Use `authinfo --debug hostname` to see what entries were found and why none matched. Check that your hostname exactly matches what's in your authinfo file.

**GPG passphrase prompts:** If you're getting prompted every time, your GPG agent might not be running or configured. Try `gpg-agent --daemon` and check your GPG agent timeout settings.

**Permission warnings:** For plain text files, run `chmod 600 ~/.authinfo` to make them readable only by you.

**File not found:** Use `authinfo --list-files` to see the search order and which files exist. You can always specify a custom file with `--file /path/to/your/authinfo`.

The tool is designed to fail securely - if it can't find or decrypt your credentials, it won't guess or provide defaults that might compromise security.

## Testing the Tool

The repository includes sample files for testing:

```bash
# Test with included sample files
make test-samples

# Test GPG functionality (uses password: "testpassword")
make test-gpg

# Run the full test suite
make test-all
```

When testing GPG functionality, note that symmetric encryption (password-based) will always prompt for the password, while public key encryption will use your GPG agent cache. The test files demonstrate both approaches.