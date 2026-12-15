package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func fail(msg string, err error) {
	fmt.Fprintf(os.Stderr, "%s: %v\n", msg, err)
	os.Exit(1)
}

func main() {
	v2 := flag.Bool("v2", false, "fetch /api/v2/traces and unwrap the TraceByIDResponse")
	useHex := flag.Bool("hex", false, "write trace/span IDs as hex instead of base64")
	outPath := flag.String("out", "", "JSON output path (default traces/<traceID>.json)")
	envFile := flag.String("env", ".env", "file of TEMPO_URL, TEMPO_USERNAME, and TEMPO_PASSWORD")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: %s [flags] <traceID>\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Fetches a trace from Tempo as protobuf, converts it to JSON, and writes a file.\n")
		fmt.Fprintf(os.Stderr, "TEMPO_URL, TEMPO_USERNAME, and TEMPO_PASSWORD come from the environment or the env file.\n")
		fmt.Fprintf(os.Stderr, "Values already set in the environment are left unchanged.\n")
		fmt.Fprintf(os.Stderr, "TEMPO_URL is the Tempo base URL.\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	traceID := flag.Arg(0)
	if traceID == "" || strings.ContainsAny(traceID, `/\`) {
		fmt.Fprintf(os.Stderr, "traceID must be a single path segment\n")
		os.Exit(2)
	}

	if err := loadEnvFile(*envFile); err != nil && !(os.IsNotExist(err) && *envFile == ".env") {
		fail("reading env file", err)
	}

	var missing []string
	for _, key := range []string{"TEMPO_URL", "TEMPO_USERNAME", "TEMPO_PASSWORD"} {
		if os.Getenv(key) == "" {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		fmt.Fprintf(os.Stderr, "missing %s\nset them in the environment or in %s\n", strings.Join(missing, ", "), *envFile)
		os.Exit(1)
	}

	data, err := fetchTrace(os.Getenv("TEMPO_URL"), os.Getenv("TEMPO_USERNAME"), os.Getenv("TEMPO_PASSWORD"), traceID, *v2)
	if err != nil {
		fail("fetching trace", err)
	}

	out, err := tracesToJSON(data, *v2, *useHex)
	if err != nil {
		fail("converting trace", err)
	}

	dest := *outPath
	if dest == "" {
		dest = filepath.Join("traces", traceID+".json")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		fail("creating output directory", err)
	}
	if err := os.WriteFile(dest, append(out, '\n'), 0o644); err != nil {
		fail("writing JSON", err)
	}
	fmt.Printf("wrote %s\n", dest)
}

// loadEnvFile sets keys that are not already present in the environment.
// Lines may be KEY=value, optionally prefixed with export, with optional quotes.
func loadEnvFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf("%s:%d: expected KEY=value", path, lineNo)
		}
		key = strings.TrimSpace(key)
		if key == "" {
			return fmt.Errorf("%s:%d: empty key", path, lineNo)
		}
		value = unquoteEnv(strings.TrimSpace(value))
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}
	return sc.Err()
}

func unquoteEnv(value string) string {
	if len(value) < 2 {
		return value
	}
	if value[0] == '"' && value[len(value)-1] == '"' {
		if unquoted, err := strconv.Unquote(value); err == nil {
			return unquoted
		}
	}
	if value[0] == '\'' && value[len(value)-1] == '\'' {
		return value[1 : len(value)-1]
	}
	return value
}
