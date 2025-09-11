# Agent Guidelines for tweet-scheduler

## Build Commands
- `go build` - Build the application
- `go run main.go` - Run the application directly
- `go build -o tweet-scheduler` - Build with custom output name

## Test Commands
- `go test ./...` - Run all tests (none currently exist)
- `go test -v` - Run tests with verbose output
- `go test -run TestName` - Run specific test (when tests are added)

## Lint Commands
- `go fmt ./...` - Format Go code
- `go vet ./...` - Run Go vet for static analysis
- `go mod tidy` - Clean up go.mod and go.sum

## Code Style Guidelines

### Imports
- Group imports: standard library first, then blank line, then third-party
- Use aliases for conflicting import names (e.g., `userlookuptypes`)
- Keep imports organized and minimal

### Naming Conventions
- Functions: camelCase (e.g., `parseTweetFile`, `postTweet`)
- Structs: PascalCase (e.g., `Config`, `TweetBlock`)
- Variables: camelCase (e.g., `apiKey`, `tweetText`)
- Constants: PascalCase or ALL_CAPS for exported constants

### Types and Structs
- Use JSON tags for configuration structs
- Use pointer receivers for methods that modify struct fields
- Define clear struct field types (string, time.Time, etc.)

### Error Handling
- Return errors early with `if err != nil { return err }`
- Use `log` package for logging errors
- Handle API errors gracefully with continue statements

### File Operations
- Use `os.ReadFile` and `os.WriteFile` for file I/O
- Set appropriate file permissions (0600 for sensitive files, 0644 for data)
- Handle file not found errors gracefully

### API Usage
- Use context.Background() for API calls
- Set environment variables for authentication
- Log API calls for debugging

### Formatting
- Use `go fmt` for consistent formatting
- Use meaningful variable names
- Keep functions focused on single responsibilities