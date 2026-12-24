package cli

import (
	"regexp"
	"strings"
)

// building is a build or a test where a command may start: at the line's start or after ;, &, |,
// (, {, do or then, behind variables and wrappers, by its name or its path.
var building = regexp.MustCompile(`(?m)(?:^|[;&|({]|\b(?:do|then|else)\s)\s*` +
	`(?:(?:\w+=\S*|time|nohup|env|nice(?:\s+-n\s*\S+|\s+-\d+)?|timeout(?:\s+-\S+)*\s+\S+|flock(?:\s+-\S+)*\s+\S+)\s+)*` +
	`(?:[^\s;&|]*/)?(?:go\s+(?:build|test|vet)|cargo\s+(?:build|check|clippy|nextest|run|test)|` +
	`(?:npm|pnpm|yarn|bun)\s+(?:build|ci|i|install|run|test)|(?:npx|pnpx|bunx|tsc|vitest|jest|playwright|pytest|make|ninja|gradlew?|mvn|xcodebuild)|` +
	`python3?\s+-m\s+pytest|cmake\s+--build|(?:dotnet|swift)\s+(?:build|test))(?:\s|[;&|)]|$)`)

var (
	quoted  = regexp.MustCompile(`'[^']*'|"(?:\\.|[^"\\])*"`)
	heredoc = regexp.MustCompile(`<<-?\s*['"]?(\w+)['"]?`)
)

// builds: command, a shell's, builds or tests on this computer: not in a heredoc or a quoted
// string, which another program is given (ir sh, ssh, a file).
func builds(command string) bool {
	var b strings.Builder
	end := ""
	for line := range strings.Lines(command) {
		if end != "" {
			if strings.TrimSpace(line) == end {
				end = ""
			}
			continue
		}
		if m := heredoc.FindStringSubmatch(line); m != nil {
			end = m[1]
		}
		b.WriteString(line)
	}
	return building.MatchString(quoted.ReplaceAllString(b.String(), `""`))
}
