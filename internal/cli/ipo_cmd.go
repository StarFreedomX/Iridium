package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/irhelp"
	"github.com/kumoSleeping/iridium/internal/tui"
)

func init() {
	localTools["ipo"] = func(args []string) int {
		if len(args) == 0 && tui.IsTerminal(os.Stdin) {
			fmt.Fprint(os.Stdout, irhelp.Command("ipo"))
			return exitDone
		}
		if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
			fmt.Fprint(os.Stdout, irhelp.Command("ipo"))
			return exitDone
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		var stdin io.Reader
		if !tui.IsTerminal(os.Stdin) {
			stdin = os.Stdin
		}
		if err := runIPOCLI(ctx, args, stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return exitError
		}
		return exitDone
	}
}

type ipoCLIOpts struct {
	phone   string
	script  string
	session string
	noZones bool
	noImage bool
	force   bool
	save    string
}

func parseIPOArgs(args []string, stdin io.Reader) (ipoCLIOpts, error) {
	var o ipoCLIOpts
	var rest []string
	flags := true
	for i := 0; i < len(args); i++ {
		a := args[i]
		if flags {
			switch {
			case a == "--":
				flags = false
				continue
			case a == "--no-image":
				o.noImage = true
				continue
			case a == "--no-zones":
				o.noZones = true
				continue
			case a == "--force":
				o.force = true
				continue
			case a == "--session" && i+1 < len(args):
				i++
				o.session = args[i]
				continue
			case strings.HasPrefix(a, "--session="):
				o.session = strings.TrimPrefix(a, "--session=")
				continue
			case a == "--phone" && i+1 < len(args):
				i++
				o.phone = args[i]
				continue
			case strings.HasPrefix(a, "--phone="):
				o.phone = strings.TrimPrefix(a, "--phone=")
				continue
			case a == "--save" && i+1 < len(args):
				i++
				o.save = args[i]
				continue
			case strings.HasPrefix(a, "--save="):
				o.save = strings.TrimPrefix(a, "--save=")
				continue
			}
			if o.phone == "" && strings.Contains(a, "@") && !strings.ContainsAny(a, " \t\n\r") {
				o.phone = a
				continue
			}
		}
		rest = append(rest, a)
	}
	o.phone = strings.TrimSpace(o.phone)
	if o.phone == "" {
		return o, errors.New("ir ipo: missing phone (<name>@<node>; see: ir help ipo)")
	}
	if len(rest) > 0 {
		o.script = strings.Join(rest, " ")
	} else if stdin != nil {
		b, err := io.ReadAll(io.LimitReader(stdin, 1<<20))
		if err != nil {
			return o, err
		}
		o.script = string(b)
	}
	o.script = strings.TrimSpace(o.script)
	if o.script == "" {
		return o, errors.New("ir ipo: empty script (see: ir help ipo)")
	}
	return o, nil
}

func runIPOCLI(parent context.Context, args []string, stdin io.Reader, out io.Writer) error {
	o, err := parseIPOArgs(args, stdin)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()
	e := newToolEnv(ctx)
	return runIPOCLIWith(o, e.exchangeIPORun, out)
}

func runIPOCLIWith(
	o ipoCLIOpts,
	callIPO func(api.PhoneRun) (api.CUResult, error),
	out io.Writer,
) error {
	wantImg := !o.noImage
	rep, err := callIPO(api.PhoneRun{
		Phone:   o.phone,
		Script:  o.script,
		Image:   &wantImg,
		Session: strings.TrimSpace(o.session),
		NoZones: o.noZones,
		Force:   o.force,
	})
	if err != nil {
		return fmt.Errorf("ir ipo on %s: %w", o.phone, err)
	}
	return writeScreenCLIResult("ipo", rep, o.noImage, o.save, "image/jpeg", true, out)
}
