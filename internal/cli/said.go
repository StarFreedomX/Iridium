package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/satori"
	"github.com/kumoSleeping/iridium/internal/search"
)

// ir say, ir read and ir find: what an agent does most in the channels (kumo, 2026-12-23), over
// the same routes as ir api, with the same rights. A channel is named by its title too.

const sayUsage = `usage: ir say <channel> [--file <path>]... <<'EOF'
       <the words>
       EOF
  the words said in that channel, from stdin as written (<at name="…"/> notifies a person or wakes
  an agent there). Where you are no member of it, it joins you first; there only what names you
  wakes you.
  --file: a file shown after the words: a path on your computer, or /@ir/<computer>@<node>/<path>.
  Prints "sent #<number>", then what was said there that you had not read. With too much unread, or
  a message naming you, nothing is sent: those messages are printed; read them, then say it again.
` + channelUsage

const readUsage = `usage: ir read <channel> [<number> | --from <number> --to <number>] [--by <name>] [--has <words>]
  what was said in that channel, whole: the latest 20 messages, one by its number, or those from one
  number to another (either alone too), at most 100 a call; the last line says how to go on.
  --by: only what that member said (their name or ID). --has: only messages with all these words.
` + channelUsage

const findUsage = `usage: ir find <words> [--by <name>] [--all]
  the latest 20 messages with all these words in the channels you are a member of: the channel and
  its ID's start, the number, who, and the words around them. None with all of several words: how
  many each word has alone.
  --by: only what that member said (their name or ID). --all: every channel you see.
`

const channelUsage = `  <channel>: its title, its ID or the start of it, or <node>/<ID>. A title of several channels is
  refused with their IDs.
`

const (
	readLatest = 20  // ir read with no range
	readMost   = 100 // a range's page
	findMost   = 20
)

// sayArgs is ir say's arguments read: where, the files, the words (saying: some were given).
type sayArgs struct {
	channel string
	files   []string
	words   []string
	saying  bool
}

func parseSay(args []string) (a sayArgs, err error) {
	for i := 0; i < len(args); i++ {
		x := args[i]
		file, isFile := strings.CutPrefix(x, "--file=")
		switch {
		case x == "--":
			a.words, a.saying = args[i+1:], true
			return a, nil
		case isFile:
			a.files = append(a.files, file)
		case x == "--file":
			if i++; i == len(args) {
				return a, errShUsage
			}
			a.files = append(a.files, args[i])
		case strings.HasPrefix(x, "--"):
			return a, fmt.Errorf("no flag %s here", x)
		case a.channel == "":
			a.channel = x
		default:
			a.words, a.saying = args[i:], true
			return a, nil
		}
	}
	if a.channel == "" {
		return a, errShUsage
	}
	return a, nil
}

func cmdSay(e *env, args []string) int {
	if helpAsked(args) {
		fmt.Fprint(e.out, sayUsage)
		return exitDone
	}
	a, err := parseSay(args)
	if err != nil {
		return shArgsFailed(e, err, sayUsage)
	}
	text := strings.Join(a.words, " ")
	if strings.TrimSpace(text) == "" && len(a.files) == 0 {
		return e.failf("no words\n%s", sayUsage)
	}
	ch, err := e.channel(a.channel)
	if err != nil {
		return e.fail(err)
	}
	for _, f := range a.files {
		var l api.FileLink
		if err := e.do("POST", "/v1/internal/links", api.AttachPath{Path: e.pathHere(f)}, &l); err != nil {
			return e.failf("--file %s: %v", f, err)
		}
		name := strings.NewReplacer("[", "［", "]", "］", "\n", " ").Replace(l.File.Name)
		text = strings.TrimSpace(text + "\n\n![" + name + "](" + l.Link + ")")
	}
	if e.join(ch) {
		fmt.Fprintln(e.out, "joined; there only what names you wakes you")
	}
	return e.apiSend(&apiCall{method: "POST", path: "/v1/message.create", satori: true,
		body: map[string]any{"channel_id": ch, "_data": map[string]any{"text": text}}})
}

// join puts the session ir runs in into channel ch, if it is no member yet, woken there by what
// names it alone: true, it did. Where it may not, what is said there next tells why.
func (e *env) join(ch string) bool {
	me, path := e.caller(), "/v1/internal/channels/"+url.PathEscape(ch)+"/members"
	var ms api.ChannelMembers
	if me == "" || e.do("GET", path, nil, &ms) != nil || slices.ContainsFunc(ms.Members, func(m api.ChannelMember) bool { return m.Session == me }) {
		return false
	}
	return e.do("POST", path, map[string]any{"session": me, "on": []any{}}, nil) == nil
}

// pathHere is p as the daemon takes it: one relative to the folder ir runs in made whole.
func (e *env) pathHere(p string) string {
	switch {
	case strings.HasPrefix(p, "/"), strings.HasPrefix(p, "~"), len(p) > 2 && p[1] == ':':
		return p
	case e.at != nil:
		return strings.TrimRight(e.at.Cwd, `/\`) + "/" + strings.TrimPrefix(p, "./")
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

func cmdRead(e *env, args []string) int {
	if helpAsked(args) {
		fmt.Fprint(e.out, readUsage)
		return exitDone
	}
	var from, to, one int64
	var by, has string
	rest, err := flagsOf(args, map[string]any{"--from": &from, "--to": &to, "--by": &by, "--has": &has}, nil)
	if err == nil && len(rest) == 2 {
		if one, err = strconv.ParseInt(strings.TrimPrefix(rest[1], "#"), 10, 64); err != nil || one < 1 {
			err = fmt.Errorf("%q is no message's number", rest[1])
		}
	}
	if err == nil && (len(rest) == 0 || len(rest) > 2 || one > 0 && (from+to > 0 || by+has != "")) {
		err = errShUsage
	}
	if err == nil && to > 0 && to < from {
		err = fmt.Errorf("--from %d is after --to %d", from, to)
	}
	if err != nil {
		return shArgsFailed(e, err, readUsage)
	}
	ch, err := e.channel(rest[0])
	if err != nil {
		return e.fail(err)
	}
	if one > 0 {
		var m satori.Message
		raw, err := e.satori("message.get", map[string]any{"channel_id": ch, "message_id": strconv.FormatInt(one, 10)})
		if err == nil {
			err = json.Unmarshal(raw, &m)
		}
		if err != nil {
			return e.fail(err)
		}
		fmt.Fprint(e.out, channelMessage(m))
		return exitDone
	}
	body := map[string]any{"channel_id": ch, "limit": readLatest}
	switch {
	case from > 0:
		body["limit"], body["next"], body["direction"] = readMost, strconv.FormatInt(from-1, 10), "after"
	case to > 0:
		body["limit"], body["next"], body["direction"] = readMost, strconv.FormatInt(to+1, 10), "before"
	}
	if by+has != "" {
		body["_data"] = map[string]any{"by": by, "q": has}
	}
	var page satori.BidiList[satori.Message]
	raw, err := e.satori("message.list", body)
	if err == nil {
		err = json.Unmarshal(raw, &page)
	}
	if err != nil {
		return e.fail(err)
	}
	var first, last int64
	more := page.Next != ""
	for _, m := range page.Data {
		n, _ := strconv.ParseInt(m.ID, 10, 64)
		if to > 0 && n > to {
			more = false
			break
		}
		if first == 0 {
			first = n
		} else {
			fmt.Fprintln(e.out)
		}
		last = n
		fmt.Fprint(e.out, channelMessage(m))
	}
	if first == 0 {
		fmt.Fprintln(e.out, "no messages")
		return exitDone
	}
	if !more || last == to && from > 0 {
		return exitDone
	}
	what, again := "earlier", "ir read "+shellWord(rest[0])
	if from > 0 {
		what, again = "more", again+fmt.Sprintf(" --from %d", last+1)
		if to > 0 {
			again += fmt.Sprintf(" --to %d", to)
		}
	} else {
		again += fmt.Sprintf(" --to %d", first-1)
	}
	if by != "" {
		again += " --by " + shellWord(by)
	}
	if has != "" {
		again += " --has " + shellWord(has)
	}
	fmt.Fprintf(e.out, "\n%s: %s\n", what, again)
	return exitDone
}

func cmdFind(e *env, args []string) int {
	if helpAsked(args) {
		fmt.Fprint(e.out, findUsage)
		return exitDone
	}
	var by string
	var all bool
	rest, err := flagsOf(args, map[string]any{"--by": &by}, map[string]*bool{"--all": &all})
	if err == nil && len(rest) == 0 {
		err = errShUsage
	}
	if err != nil {
		return shArgsFailed(e, err, findUsage)
	}
	find := func(q string, limit int) (hits []api.RecallHit, err error) {
		err = e.do("POST", "/v1/internal/recall", api.Recall{Q: q, By: by, All: all, Limit: limit}, &hits)
		return hits, err
	}
	q := strings.Join(rest, " ")
	hits, err := find(q, findMost)
	if err != nil {
		return e.fail(err)
	}
	// None has all the words: what each finds alone says which of them to change.
	var alone []string
	if len(hits) == 0 {
		words := slices.DeleteFunc(strings.Fields(q), func(w string) bool { return search.Query(w) == "" })
		if len(words) < 2 {
			words = nil
		}
		for _, w := range words {
			found, err := find(w, api.RecallMax)
			if err != nil {
				return e.fail(err)
			}
			n := strconv.Itoa(len(found))
			if len(found) == api.RecallMax {
				n += "+"
			}
			alone = append(alone, w+" "+n)
		}
	}
	for _, h := range hits {
		fmt.Fprintf(e.out, "%s (%s) #%d %s: %s\n", h.Name, h.Channel[:min(8, len(h.Channel))], h.Seq, h.Who, h.Head)
	}
	switch {
	case len(hits) == findMost:
		fmt.Fprintf(e.out, "the latest %d; more words or --by narrow them. One whole: ir read <channel> <number>\n", findMost)
	case len(hits) > 0:
		fmt.Fprintln(e.out, "one whole: ir read <channel> <number>")
	case all || e.caller() == "":
		fmt.Fprintln(e.out, "no messages")
	default:
		fmt.Fprintln(e.out, "no messages in the channels you are a member of; --all: every channel you see")
	}
	if len(alone) > 0 {
		fmt.Fprintf(e.out, "each word alone: %s\n", strings.Join(alone, ", "))
	}
	return exitDone
}

// channelMessage is a channel's message as an agent reads it: its number, who, when, then its
// words, whole.
func channelMessage(m satori.Message) string {
	who := ""
	if m.User != nil {
		who = cmp.Or(m.User.Name, m.User.ID)
	}
	if m.Member != nil {
		who = cmp.Or(m.Member.Nick, who)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "#%s %s (%s)", m.ID, who, time.UnixMilli(m.CreatedAt).Format("2006-01-02 15:04"))
	var words []satori.Element
	for _, el := range satori.Parse(m.Content) {
		switch {
		case el.Type == "quote":
			fmt.Fprintf(&b, ", answers #%s", el.Attr("id"))
		case el.Type == "choice":
			fmt.Fprintf(&b, ", chose a button of #%s", el.Attr("of"))
		case strings.HasPrefix(el.Type, satori.Adapter+":"): // what its agent did, not words
		default:
			words = append(words, el)
		}
	}
	b.WriteString(":\n")
	b.WriteString(satori.Plain(words, func(f satori.Element) string {
		return "\n[" + f.Type + ": " + cmp.Or(f.Attr("path"), f.Attr("title"), f.Attr("src")) + "]"
	}))
	b.WriteString("\n")
	return b.String()
}

// channel is the ID of the channel ref names for ir say and ir read: by its title, its ID or the
// start of it, or <node>/<ID>. An ID the list has not goes as it is: the server says why not.
func (e *env) channel(ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if isChannelID(ref) {
		return ref, nil
	}
	_, id, there := strings.Cut(ref, "/")
	if !there {
		id = ref
	}
	for _, archived := range []bool{false, true} {
		l, err := e.channels(archived)
		if err != nil {
			return "", err
		}
		var titled, started []satori.Channel
		for _, c := range l {
			switch {
			case strings.EqualFold(strings.TrimSpace(c.Name), ref):
				titled = append(titled, c)
			case len(id) >= 4 && strings.HasPrefix(c.ID[strings.LastIndex(c.ID, "/")+1:], id):
				started = append(started, c)
			}
		}
		for _, hits := range [][]satori.Channel{titled, started} {
			if len(hits) == 1 {
				return hits[0].ID, nil
			}
			if len(hits) > 1 {
				var b strings.Builder
				for _, c := range hits {
					fmt.Fprintf(&b, "\n  %s  %s", c.ID, c.Name)
				}
				return "", fmt.Errorf("%s names %d channels; give the ID of one:%s", ref, len(hits), b.String())
			}
		}
	}
	if there && isChannelID(id) {
		return ref, nil
	}
	return "", fmt.Errorf("no channel %q (its title, its ID or the start of it, or <node>/<ID>; ir api channel.list --all --pick id,name lists them)", ref)
}

// channels are the channels the caller sees, the folders left out; archived: those archived too.
func (e *env) channels(archived bool) ([]satori.Channel, error) {
	c := &apiCall{method: "POST", path: "/v1/channel.list", satori: true, body: map[string]any{"_data": map[string]any{"all": archived}}}
	raw, err := e.call(c)
	if err == nil {
		raw, err = e.rest(c, raw)
	}
	if err != nil {
		return nil, err
	}
	var l struct {
		Data []struct {
			ID   string `json:"id"`
			Type int    `json:"type"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &l); err != nil {
		return nil, err
	}
	out := make([]satori.Channel, 0, len(l.Data))
	for _, x := range l.Data {
		if x.Type != satori.ChannelCategory {
			out = append(out, satori.Channel{ID: x.ID, Name: x.Name})
		}
	}
	return out, nil
}

// isChannelID: s is a channel's whole ID (a UUID).
func isChannelID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, r := range s {
		dash := i == 8 || i == 13 || i == 18 || i == 23
		if dash != (r == '-') || !dash && !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return true
}

func helpAsked(args []string) bool {
	return len(args) > 0 && (args[0] == "-h" || args[0] == "--help")
}

// flagsOf reads the flags of args into vals (a *string, or a *int64 above 0: "--x v" or "--x=v")
// and set; the words that are none, in order.
func flagsOf(args []string, vals map[string]any, set map[string]*bool) (rest []string, err error) {
	for i := 0; i < len(args); i++ {
		if !strings.HasPrefix(args[i], "--") {
			rest = append(rest, args[i])
			continue
		}
		name, v, has := strings.Cut(args[i], "=")
		if b := set[name]; b != nil && !has {
			*b = true
			continue
		}
		p, ok := vals[name]
		if !ok {
			return nil, fmt.Errorf("no flag %s here", name)
		}
		if !has {
			if i++; i == len(args) {
				return nil, fmt.Errorf("%s needs a value", name)
			}
			v = args[i]
		}
		switch p := p.(type) {
		case *string:
			*p = v
		case *int64:
			if *p, err = strconv.ParseInt(strings.TrimPrefix(v, "#"), 10, 64); err != nil || *p < 1 {
				return nil, fmt.Errorf("%s takes a message's number, not %q", name, v)
			}
		}
	}
	return rest, nil
}

// shellWord is s as a word a shell reads back as it is.
func shellWord(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\n'\"\\$`&|;<>()*?[]{}#~!") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
