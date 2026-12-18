// Package dj asks an AI that is installed on the Mac to choose songs of the
// library: the Super DJ. It runs the command of Claude Code or Codex, which
// brings its own account, without any tool: it can only answer.
package dj

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// Brain is an AI that can choose the music.
type Brain struct {
	Name    string // what the preferences call it, and its command
	Title   string
	Models  []string      // the first one is the default; "" is its own default
	Usual   time.Duration // how long an answer takes, until it is known
	Install string        // where to get it

	run func(ctx context.Context, dir, model string, r Request) ([]byte, error)
}

// Brains are the ones the app knows.
var Brains = []Brain{
	{
		Name: "claude", Title: "Claude", Models: []string{"haiku", "sonnet", "opus"},
		Usual: 8 * time.Second, Install: "claude.com/claude-code", run: runClaude,
	},
	{
		Name: "codex", Title: "Codex", Models: []string{""},
		Usual: 12 * time.Second, Install: "developers.openai.com/codex", run: runCodex,
	},
}

// Find returns the brain with that name.
func Find(name string) (Brain, bool) {
	for _, b := range Brains {
		if b.Name == name {
			return b, true
		}
	}
	return Brain{}, false
}

// Installed reports whether its command is there.
func (b Brain) Installed() bool {
	_, err := exec.LookPath(b.Name)
	return err == nil
}

// Model returns the model with that name, or the default one.
func (b Brain) Model(name string) string {
	for _, m := range b.Models {
		if m == name {
			return m
		}
	}
	return b.Models[0]
}

// Label names the brain and its model.
func (b Brain) Label(model string) string {
	if model = b.Model(model); model == "" {
		return b.Name
	}
	return b.Name + " · " + model
}

// Ask returns the songs that the brain chooses for r. Canceling ctx stops it.
func (b Brain) Ask(ctx context.Context, model string, r Request) (Answer, error) {
	// An empty directory: the one of the app may have instructions for agents.
	dir, err := os.MkdirTemp("", "mixtui-dj-")
	if err != nil {
		return Answer{}, err
	}
	defer os.RemoveAll(dir)
	for name, text := range map[string]string{systemFile: r.system(), schemaFile: r.schema()} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			return Answer{}, err
		}
	}
	out, err := b.run(ctx, dir, b.Model(model), r)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return Answer{}, ctxErr
	}
	if err != nil {
		return Answer{}, fmt.Errorf("%s: %w", b.Title, err)
	}
	return parseAnswer(out, len(r.Songs)+len(r.More))
}

// The files of a request, in its directory.
const systemFile, schemaFile, answerFile = "system.txt", "schema.json", "answer.json"

// claudeArgs runs Claude without tools, and without the settings,
// instructions, plugins and servers of the user. The songs go in the system
// prompt: Claude keeps it for a while, and the next message reuses it.
func claudeArgs(model, schema string) []string {
	return []string{
		"-p", "--safe-mode", "--tools", "", "--strict-mcp-config", "--setting-sources", "",
		"--disable-slash-commands", "--no-session-persistence",
		"--model", model, "--system-prompt-file", systemFile,
		"--output-format", "json", "--json-schema", schema,
	}
}

func runClaude(ctx context.Context, dir, model string, r Request) ([]byte, error) {
	out, stderr, err := command(ctx, dir, r.prompt(), "claude", claudeArgs(model, r.schema())...)
	var reply struct {
		IsError bool            `json:"is_error"`
		Result  string          `json:"result"`
		Answer  json.RawMessage `json:"structured_output"`
	}
	if json.Unmarshal(out, &reply) != nil {
		return nil, explain(err, stderr)
	}
	if reply.IsError || err != nil {
		return nil, explain(err, reply.Result+"\n"+stderr)
	}
	if len(reply.Answer) == 0 {
		return nil, errors.New("it did not choose anything, try again")
	}
	return reply.Answer, nil
}

// codexTools are the features of Codex that let it do something else than
// answer. Its read-only sandbox is not enough: it stops it from writing, but it
// can still read the files of the user. A version that does not know one of
// them refuses to run, rather than running with it.
var codexTools = []string{
	"shell_tool", "unified_exec", "code_mode_host", "view_image", "apps", "plugins", "hooks",
	"browser_use", "computer_use", "image_generation", "multi_agent",
}

func codexArgs(dir, model string) []string {
	args := []string{"exec"}
	for _, f := range codexTools {
		args = append(args, "--disable", f)
	}
	args = append(args,
		"--sandbox", "read-only", "--skip-git-repo-check", "--ephemeral",
		"--ignore-user-config", "--ignore-rules", "-C", dir,
		"--output-schema", filepath.Join(dir, schemaFile), "-o", filepath.Join(dir, answerFile),
	)
	if model != "" {
		args = append(args, "-m", model)
	}
	return append(args, "-") // the prompt comes from the input
}

func runCodex(ctx context.Context, dir, model string, r Request) ([]byte, error) {
	_, stderr, err := command(ctx, dir, r.system()+"\n"+r.prompt(), "codex", codexArgs(dir, model)...)
	if err != nil {
		return nil, explain(err, stderr)
	}
	out, err := os.ReadFile(filepath.Join(dir, answerFile))
	if err != nil {
		return nil, errors.New("it did not choose anything, try again")
	}
	return out, nil
}

// command runs a program in dir with input, in a process group of its own:
// canceling ctx ends the programs it started too.
func command(ctx context.Context, dir, input, name string, args ...string) (stdout []byte, stderr string, err error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(input)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	var out, errs strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errs
	err = cmd.Run()
	return []byte(out.String()), errs.String(), err
}

// logLine is a line of the log of Codex, or one of its tips.
var logLine = regexp.MustCompile(`^(\d{4}-\d\d-\d\dT|WARNING|- To |Reading )`)

// explain turns what a brain said when it failed into one short error.
func explain(err error, said string) error {
	text := strings.ToLower(said)
	has := func(parts ...string) bool {
		for _, p := range parts {
			if strings.Contains(text, p) {
				return true
			}
		}
		return false
	}
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return errors.New("it is not installed")
	case has("unknown option", "unknown feature", "unexpected argument"):
		return errors.New("this version is too old or too new for mixtui, update it")
	case has("/login", "not logged in", "codex login", "401", "invalid api key", "authentication"):
		return errors.New("you are not logged in, run it once in a terminal")
	case has("usage limit", "rate limit", "limit reached", "hit your limit", "429"):
		return errors.New("you reached the limit of your plan, try later")
	}
	for _, line := range strings.Split(said, "\n") {
		if line = clean(line); line != "" && !logLine.MatchString(line) {
			if r := []rune(line); len(r) > 160 {
				line = string(r[:160]) + "…"
			}
			return errors.New(line)
		}
	}
	if err != nil {
		return err
	}
	return errors.New("it did not answer, try again")
}
