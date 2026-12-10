// Package config reads the startup settings of the server from flags,
// environment variables and secret files.
package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// The scheduler looks for due Companies once a minute.
	minPollInterval = time.Minute
	// More requests at once than this is abuse of an ATS.
	maxPerHostLimit = 32
	envPrefix       = "REXXAR_"
)

// Config holds the startup settings. AccessToken and LLMAPIKey are secrets: do
// not log a Config.
type Config struct {
	Addr         string
	DBPath       string
	BackupDir    string
	BackupKeep   int
	PerHostLimit int
	PollInterval time.Duration
	Embeddings   bool
	ModelPath    string
	// ClusterSimilarity and ClusterMinSize cut the clusters of similar Jobs.
	ClusterSimilarity float64
	ClusterMinSize    int
	LLMProvider       string
	LLMModel          string
	LLMBaseURL        string

	// AccessToken is empty when calls need no token.
	AccessToken string
	LLMAPIKey   string
}

// Load reads the settings. The environment variable of a flag is REXXAR_ and
// the flag name in capitals, and it overrides the flag. A secret has no flag: it
// comes from its variable, or from the file that the variable with _FILE added
// names. lookup has the form of os.LookupEnv, and usage goes to output.
func Load(args []string, lookup func(string) (string, bool), output io.Writer) (Config, error) {
	var c Config
	flags := flag.NewFlagSet("server", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.StringVar(&c.Addr, "addr", "127.0.0.1:8080", "address to listen on")
	flags.StringVar(&c.DBPath, "db", "rexxar.db", "path of the SQLite database")
	flags.StringVar(&c.BackupDir, "backup-dir", "", `directory of the database backups (default "backups" next to the database)`)
	flags.IntVar(&c.BackupKeep, "backup-keep", 7, "number of daily backups, and of pre-migration backups, to keep")
	flags.IntVar(&c.PerHostLimit, "per-host-limit", 1, "requests to one host at the same time")
	flags.DurationVar(&c.PollInterval, "poll-interval", 6*time.Hour, "poll interval of a Company that has none")
	flags.BoolVar(&c.Embeddings, "embeddings", false, "turn on embeddings (off by default); the first start downloads the model (about 135 MB)")
	flags.StringVar(&c.ModelPath, "model-path", "", `directory of the embedding model (default "models/bge-small-en-v1.5" next to the database)`)
	flags.Float64Var(&c.ClusterSimilarity, "cluster-similarity", 0.8, "mean similarity that joins Jobs into a cluster, above 0 and up to 1 (needs embeddings)")
	flags.IntVar(&c.ClusterMinSize, "cluster-min-size", 3, "smallest number of Jobs in a cluster (needs embeddings)")
	flags.StringVar(&c.LLMProvider, "llm-provider", "", "LLM provider (not used yet)")
	flags.StringVar(&c.LLMModel, "llm-model", "", "LLM model (not used yet)")
	flags.StringVar(&c.LLMBaseURL, "llm-base-url", "", "base URL of the LLM API (not used yet)")
	flags.Usage = func() {
		_, _ = fmt.Fprintf(output, "An environment variable overrides its flag: -per-host-limit is %sPER_HOST_LIMIT.\n", envPrefix)
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return Config{}, err
	}
	// The argument is not shown, because it can be a secret in the wrong place.
	if flags.NArg() > 0 {
		return Config{}, errors.New("unexpected argument; write a boolean flag as -name=false")
	}

	var failed error
	flags.VisitAll(func(f *flag.Flag) {
		name := envPrefix + strings.ToUpper(strings.ReplaceAll(f.Name, "-", "_"))
		if value, _ := lookup(name); value != "" {
			if err := flags.Set(f.Name, value); err != nil {
				failed = errors.Join(failed, fmt.Errorf("%s: %w", name, err))
			}
		}
	})
	if failed != nil {
		return Config{}, failed
	}

	if c.BackupDir == "" {
		c.BackupDir = filepath.Join(filepath.Dir(c.DBPath), "backups")
	}

	var err error
	if c.AccessToken, err = secret(lookup, envPrefix+"ACCESS_TOKEN"); err != nil {
		return Config{}, err
	}
	// The token travels in an HTTP header, which a browser limits to ASCII.
	if strings.ContainsFunc(c.AccessToken, func(r rune) bool { return r < '!' || r > '~' }) {
		return Config{}, errors.New(envPrefix + "ACCESS_TOKEN: use only printable ASCII characters and no spaces")
	}
	if c.LLMAPIKey, err = secret(lookup, envPrefix+"LLM_API_KEY"); err != nil {
		return Config{}, err
	}
	return c, c.validate()
}

// secret returns the value of the variable name, or the content of the file
// that name_FILE gives. A variable that is set but empty is an error, so that a
// mistake does not turn the access token off.
func secret(lookup func(string) (string, bool), name string) (string, error) {
	value, direct := lookup(name)
	path, fromFile := lookup(name + "_FILE")
	switch {
	case direct && fromFile:
		return "", fmt.Errorf("set only one of %s and %s_FILE", name, name)
	case fromFile:
		name += "_FILE"
		content, err := os.ReadFile(path) //nolint:gosec // The user names the file.
		if err != nil {
			// The path is not shown: it is the secret, if that was put here.
			var pathErr *fs.PathError
			if errors.As(err, &pathErr) {
				err = pathErr.Err
			}
			return "", fmt.Errorf("%s: cannot read the file: %w", name, err)
		}
		value = strings.TrimRight(string(content), "\r\n")
	case !direct:
		return "", nil
	}
	if value == "" {
		return "", fmt.Errorf("%s: the value is empty", name)
	}
	return value, nil
}

func (c Config) validate() error {
	if _, _, err := net.SplitHostPort(c.Addr); err != nil {
		return fmt.Errorf("addr: %w", err)
	}
	if c.DBPath == "" {
		return errors.New("db: the path is empty")
	}
	if c.BackupKeep < 1 {
		return errors.New("backup-keep: must be 1 or more")
	}
	if c.PerHostLimit < 1 || c.PerHostLimit > maxPerHostLimit {
		return fmt.Errorf("per-host-limit: must be from 1 to %d", maxPerHostLimit)
	}
	if c.PollInterval < minPollInterval {
		return fmt.Errorf("poll-interval: must be %s or more", minPollInterval)
	}
	// Written so that NaN fails too.
	if !(c.ClusterSimilarity > 0 && c.ClusterSimilarity <= 1) {
		return errors.New("cluster-similarity: must be above 0 and up to 1")
	}
	if c.ClusterMinSize < 2 {
		return errors.New("cluster-min-size: must be 2 or more")
	}
	if c.LLMProvider == "" && (c.LLMModel != "" || c.LLMBaseURL != "") {
		return errors.New("llm-model and llm-base-url need llm-provider")
	}
	if c.LLMBaseURL != "" {
		// The URL and the parse error are not shown: they can hold a password.
		u, err := url.Parse(c.LLMBaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
			return errors.New("llm-base-url: use an http or https URL without a user name or password")
		}
	}
	return nil
}
