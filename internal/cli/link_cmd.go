package cli

import (
	"cmp"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/irhelp"
)

// linkPoll is how often ir link asks how its request stands.
var linkPoll = time.Second

// linkCmd is ir link: a Link asked for, and the ones asked of this Iridium answered.
func linkCmd(e adminEnv, args []string, stdout, stderr io.Writer) int {
	usage := func() int {
		fmt.Fprint(stderr, irhelp.Command("link"))
		return 2
	}
	var pos []string
	flags := map[string]bool{}
	for _, a := range args {
		switch a {
		case "--share", "--both", "--member":
			flags[a] = true
		default:
			if strings.HasPrefix(a, "-") {
				fmt.Fprintf(stderr, "ir link: unknown option %s\n", a)
				return usage()
			}
			pos = append(pos, a)
		}
	}
	member, way := flags["--member"], flags["--share"] || flags["--both"]
	switch {
	case len(pos) == 1 && pos[0] == "ls" && len(flags) == 0:
		return linkList(e, stdout, stderr)
	case len(pos) == 2 && pos[0] == "accept" && !way:
		return linkAnswer(e, pos[1], true, member, stdout, stderr)
	case len(pos) == 2 && pos[0] == "deny" && len(flags) == 0:
		return linkAnswer(e, pos[1], false, false, stdout, stderr)
	case len(pos) == 2 && pos[0] == "ask" && len(flags) == 0:
		if _, err := e.call(http.MethodPost, "/v1/internal/nodes/"+url.PathEscape(pos[1])+"/ask-access", api.NewLinkAccessAsk{Admin: true}, nil); err != nil {
			return failed(stderr, "link", err)
		}
		fmt.Fprintf(stdout, "已申请 %s 的 Member，待对方批准\n", pos[1])
		return 0
	case len(pos) == 1 && strings.ContainsAny(pos[0], ".:") && !(flags["--share"] && flags["--both"]):
		if member && !way {
			fmt.Fprintln(stderr, "ir link: --member 需与 --share 或 --both 同用")
			return 2
		}
		req := api.NewServerLink{V: 2, URL: pos[0], Member: member}
		if !strings.Contains(req.URL, "://") {
			req.URL = "https://" + req.URL
		}
		if !flags["--share"] {
			req.Back = &api.LinkScope{Only: !flags["--both"]}
		}
		return linkNew(e, req, stdout, stderr)
	}
	return usage()
}

// linkNew asks for the Link and waits till the other Iridium answers.
func linkNew(e adminEnv, req api.NewServerLink, stdout, stderr io.Writer) int {
	var l api.ServerLink
	if _, err := e.call(http.MethodPost, "/v1/internal/serverlinks", req, &l); err != nil {
		return failed(stderr, "link", err)
	}
	told := false
	for id := l.ID; ; time.Sleep(linkPoll) {
		var links []api.ServerLink
		if _, err := e.call(http.MethodGet, "/v1/internal/serverlinks", nil, &links); err != nil {
			return failed(stderr, "link", err)
		}
		i := slices.IndexFunc(links, func(x api.ServerLink) bool { return x.ID == id })
		if i < 0 {
			fmt.Fprintln(stderr, "ir link: 申请已撤回")
			return 1
		}
		l = links[i]
		switch l.Pairing {
		case "":
			fmt.Fprintf(stdout, "已连接  %s\n", l.Name)
			return 0
		case "denied":
			fmt.Fprintln(stderr, "ir link: 对方已拒绝")
			return 1
		case "expired":
			fmt.Fprintln(stderr, "ir link: 申请已过期")
			return 1
		case "refused":
			fmt.Fprintf(stderr, "ir link: %s\n", cmp.Or(l.Error, "对方未受理"))
			return 1
		}
		if !told && l.Code != "" {
			told = true
			if l.Confirm != "" {
				fmt.Fprintf(stdout, "确认  %s\n", l.Confirm)
			}
			fmt.Fprintf(stdout, "命令  ir link accept %s\n等待对方确认（10 分钟内有效）\n", l.Code)
		}
	}
}

// linkWay is what a request asks for, seen from the Iridium that answers.
func linkWay(back *api.LinkScope) string {
	switch {
	case back == nil:
		return "对方共享"
	case back.Only:
		return "使用本机"
	}
	return "双向"
}

// linkAsked are the Link requests waiting for this Iridium, each with what it asks.
func linkAsked(e adminEnv) (needs []api.Need, what []string, err error) {
	var all api.Needs
	if _, err = e.call(http.MethodGet, "/v1/internal/needs", nil, &all); err != nil {
		return nil, nil, err
	}
	for _, n := range all.Pending {
		w := ""
		switch {
		case n.Kind == api.NeedLinkConfirm:
			w = linkWay(n.ReturnScope)
		case n.Kind == api.NeedAppJoin && n.ReturnLink != "":
			w = "使用本机"
		case n.Kind == api.NeedLinkAccess && n.LinkAccess != nil && n.LinkAccess.Admin:
			w = "申请 Member"
		case n.Kind == api.NeedLinkAccess:
			w = "申请权限"
		case n.Kind == api.NeedLinkOffer:
			w = "对方共享"
		default:
			continue
		}
		needs, what = append(needs, n), append(what, w)
	}
	return needs, what, nil
}

func linkList(e adminEnv, stdout, stderr io.Writer) int {
	needs, what, err := linkAsked(e)
	if err != nil {
		return failed(stderr, "link", err)
	}
	var links []api.ServerLink
	if _, err := e.call(http.MethodGet, "/v1/internal/serverlinks", nil, &links); err != nil {
		return failed(stderr, "link", err)
	}
	var rows [][]string
	for i, n := range needs {
		rows = append(rows, []string{"待接受", n.Name, what[i], n.ID})
	}
	states := map[string]string{"asking": "连接中", "pending": "待对方确认", "denied": "已拒绝", "expired": "已过期", "refused": "未受理"}
	for _, l := range links {
		state := cmp.Or(states[l.Pairing], l.Pairing)
		switch {
		case l.Pairing != "":
		case !l.On:
			state = "已关闭"
		case l.Connected:
			state = "已连接"
		default:
			state = "已断开"
		}
		rows = append(rows, []string{state, l.Name, l.URL, l.Code})
	}
	if len(rows) == 0 {
		fmt.Fprintln(stdout, "无 Link")
		return 0
	}
	table(stdout, rows)
	return 0
}

// linkAnswer accepts or denies the request ref names: its code, or its ID as ir link ls lists it.
func linkAnswer(e adminEnv, ref string, allow, member bool, stdout, stderr io.Writer) int {
	needs, _, err := linkAsked(e)
	if err != nil {
		return failed(stderr, "link", err)
	}
	name, waits := "", false
	if i := slices.IndexFunc(needs, func(n api.Need) bool { return n.ID == ref }); i >= 0 {
		n := needs[i]
		if member && (n.Kind == api.NeedLinkAccess || n.Kind == api.NeedLinkOffer || n.Kind == api.NeedLinkConfirm && n.ReturnScope == nil) {
			fmt.Fprintln(stderr, "ir link: 该申请不使用本机，--member 不适用")
			return 2
		}
		var st api.NeedReply
		if _, err := e.call(http.MethodPost, "/v1/internal/needs/"+url.PathEscape(ref), api.NeedAnswer{Allow: allow, Member: member}, &st); err != nil {
			return failed(stderr, "link", err)
		}
		if st.State == "failed" {
			fmt.Fprintf(stderr, "ir link: %s\n", st.Error)
			return 1
		}
		name = n.Name
	} else {
		var v api.LinkConfirmation
		if _, err := e.call(http.MethodGet, "/v1/internal/link/confirm?code="+url.QueryEscape(ref), nil, &v); err != nil {
			return failed(stderr, "link", err)
		}
		if member && v.Back == nil {
			fmt.Fprintln(stderr, "ir link: 该申请不使用本机，--member 不适用")
			return 2
		}
		if _, err := e.call(http.MethodPost, "/v1/internal/link/confirm", api.ConfirmLink{Code: ref, Deny: !allow, Member: member}, nil); err != nil {
			return failed(stderr, "link", err)
		}
		name, waits = v.Name, v.Back != nil && !v.Admin
	}
	if !allow {
		fmt.Fprintf(stdout, "已拒绝  %s\n", name)
		return 0
	}
	fmt.Fprintf(stdout, "已接受  %s\n", name)
	if waits {
		fmt.Fprintln(stdout, "共享本机待管理员批准")
	}
	return 0
}
