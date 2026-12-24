package cli

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kumoSleeping/iridium/internal/api"
	joining "github.com/kumoSleeping/iridium/internal/computer/join"
)

const botUsage = `用法：ir bot
      ir bot new <名称> (--env <文件>:<变量> | --into <文件>) [--channel <频道>] [--at <地址>]
      ir bot connect <名称> (--env <文件>:<变量> | --into <文件>) [--channel <频道>] [--at <地址>]
      ir bot disconnect <名称>
      ir bot join <名称> <频道>
      ir bot leave <名称> <频道>
  不带参数：列出 Bot、所在频道和接入状态。
  new         新建 Bot 并接入一个程序
  connect     把程序接入已有的、未接入的 Bot
  disconnect  取消接入，TOKEN 作废，Bot 保留
  join        让 Bot 加入频道；Bot 只在加入的频道里收发消息
  leave       让 Bot 退出频道
  --env       TOKEN 写进 .env 文件的一行 <变量>=<TOKEN>，如 --env .env:IR_TOKEN；不打印
  --into      TOKEN 单独写进一个文件；不打印
  --channel   接入后加入的频道
  --at        另一台机器上的 Iridium，如 ir.example.com；默认本机
  有管理权限的人（及其轮次中的 agent）直接生效；其余的打印配对码，由管理者在网页上批准。
  程序以 Authorization: Bearer <TOKEN> 连接打印出的地址（Satori）；Bot 唤醒的 agent 具有 Bot 创建者的权限。
例子：
  ir bot new 天气 --env .env:IR_TOKEN --channel 闲聊
  ir bot connect 天气 --env .env:IR_TOKEN --at ir.example.com
` + channelUsage

// botPoll is how often ir bot asks how its request stands.
var botPoll = 2 * time.Second

// cmdBot is ir bot: the Bots, one made and connected, in and out of a channel.
func cmdBot(e *env, args []string) int {
	if len(args) == 0 {
		return botList(e)
	}
	if helpAsked(args) || helpAsked(args[1:]) {
		fmt.Fprint(e.out, botUsage)
		return exitDone
	}
	var to botFile
	var channel, at string
	rest, err := flagsOf(args[1:], map[string]any{"--env": &to.env, "--into": &to.into, "--channel": &channel, "--at": &at}, nil)
	if err != nil {
		return shArgsFailed(e, err, botUsage)
	}
	plain := to == botFile{} && channel == "" && at == ""
	switch {
	case (args[0] == "new" || args[0] == "connect") && len(rest) == 1:
		if err := to.parse(); err != nil {
			return shArgsFailed(e, err, botUsage)
		}
		return botConnect(e, api.PairRequest{Name: rest[0], Make: args[0] == "new", Channel: channel}, to, at)
	case args[0] == "disconnect" && len(rest) == 1 && plain:
		if err := e.do("DELETE", "/v1/internal/apps/"+url.PathEscape(rest[0])+"/token", nil, nil); err != nil {
			return e.fail(err)
		}
		fmt.Fprintf(e.out, "已取消接入 %s\n", rest[0])
		return exitDone
	case (args[0] == "join" || args[0] == "leave") && len(rest) == 2 && plain:
		b, err := e.bot(rest[0])
		if err != nil {
			return e.fail(err)
		}
		return botIn(e, b.Name, b.ID, rest[1], args[0] == "join")
	}
	fmt.Fprint(e.err, botUsage)
	return exitError
}

// bots are the Bots of the Iridium ir speaks to, a Bot's ID as people name it.
func (e *env) bots() ([]api.App, error) {
	if err := e.loadNode(); err != nil {
		return nil, err
	}
	var all api.Apps
	if err := e.do("GET", "/v1/internal/apps", nil, &all); err != nil {
		return nil, err
	}
	var out []api.App
	for _, a := range all.Apps {
		if a.Type == api.TypeBot {
			a.ID = e.node + "/" + a.ID
			out = append(out, a)
		}
	}
	return out, nil
}

// bot is the Bot ref names: its name or its ID.
func (e *env) bot(ref string) (api.App, error) {
	bots, err := e.bots()
	if err != nil {
		return api.App{}, err
	}
	i := slices.IndexFunc(bots, func(a api.App) bool { return strings.EqualFold(a.Name, ref) || a.ID == ref })
	if i < 0 {
		return api.App{}, fmt.Errorf("没有名为 %s 的 Bot", ref)
	}
	return bots[i], nil
}

func botList(e *env) int {
	bots, err := e.bots()
	if err != nil {
		return e.fail(err)
	}
	if len(bots) == 0 {
		fmt.Fprintln(e.out, "没有 Bot（新建：ir bot new，见 ir bot --help）")
		return exitDone
	}
	for _, a := range bots {
		state := "未接入"
		switch {
		case a.Online:
			state = "已连接"
		case a.HasToken:
			state = "已接入，未连接"
		}
		in := make([]string, len(a.Channels))
		for i, c := range a.Channels {
			in[i] = c.Name
		}
		fmt.Fprintf(e.out, "%s  %s  频道：%s\n", a.Name, state, cmp.Or(strings.Join(in, "、"), "无"))
	}
	return exitDone
}

// botConnect makes or finds the Bot req names, gives it to the program TOKEN file to is for, and
// puts it in req's channel: at once where the one asking may, else as a person allows it. at: the
// Iridium's address, "" this computer's.
func botConnect(e *env, req api.PairRequest, to botFile, at string) int {
	ask := e.do
	if at != "" {
		base, err := joining.Address(at)
		if err != nil {
			return e.fail(err)
		}
		ask = func(method, path string, body, out any) error { return askAt(base, method, path, body, out) }
	} else if req.Channel != "" {
		ch, err := e.channel(req.Channel)
		if err != nil {
			return e.fail(err)
		}
		req.Channel = ch
	}
	var p api.Pairing
	if err := ask("POST", "/v1/internal/pair", req, &p); err != nil {
		return e.fail(err)
	}
	if p.Code != "" {
		fmt.Fprintf(e.out, "配对码 %s：在 %s 的网页上批准（10 分钟内有效）\n", p.Code, cmp.Or(at, "Iridium"))
	}
	var st api.PairState
	for {
		if err := ask("GET", "/v1/internal/pair/"+url.PathEscape(p.Request), nil, &st); err != nil {
			return e.fail(err)
		}
		if st.Status != "pending" {
			break
		}
		time.Sleep(botPoll)
	}
	switch st.Status {
	case "allowed":
	case "denied":
		return e.failf("申请被拒绝")
	default:
		return e.failf("申请已过期")
	}
	if err := to.write(st.Token); err != nil {
		return e.fail(err)
	}
	fmt.Fprintf(e.out, "已接入 %s（%s）\n地址 %s\nTOKEN 在 %s\n", st.Name, st.Login, st.Endpoint, to.where())
	for _, ch := range st.Channels {
		fmt.Fprintf(e.out, "频道 %s（%s）\n", ch.Name, ch.ID)
	}
	asked := func(c api.BotChannel) bool {
		return strings.HasPrefix(c.ID, req.Channel) || strings.EqualFold(c.Name, req.Channel)
	}
	switch {
	case req.Channel != "" && !slices.ContainsFunc(st.Channels, asked):
		return e.failf("未加入频道 %s：ir bot join %s <频道>", req.Channel, shellWord(st.Name))
	case len(st.Channels) == 0:
		fmt.Fprintf(e.out, "尚未加入频道：ir bot join %s <频道>\n", shellWord(st.Name))
	}
	return exitDone
}

// botIn puts Bot id (called name) among channel ref's people, or takes it out.
func botIn(e *env, name, id, ref string, in bool) int {
	ch, err := e.channel(ref)
	if err != nil {
		return e.fail(err)
	}
	method := "PUT"
	if !in {
		method = "DELETE"
	}
	if err := e.do(method, "/v1/internal/channels/"+url.PathEscape(ch)+"/people/"+url.PathEscape(id), nil, nil); err != nil {
		return e.fail(err)
	}
	if in {
		fmt.Fprintf(e.out, "%s 已加入 %s\n", name, ref)
	} else {
		fmt.Fprintf(e.out, "%s 已退出 %s\n", name, ref)
	}
	return exitDone
}

// askAt is a request to the Iridium at base, as no one.
func askAt(base, method, path string, body, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, base+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		var ae api.Error
		if json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&ae) != nil || ae.Text() == "" {
			return fmt.Errorf("%s: HTTP %d", base, resp.StatusCode)
		}
		return errors.New(ae.Text())
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// botFile is where a TOKEN goes: a line of a .env file (env, "<file>:<VAR>"), or a file of its own.
type botFile struct{ env, into string }

func (f *botFile) parse() error {
	if (f.env == "") == (f.into == "") {
		return errShUsage
	}
	if f.into != "" {
		return nil
	}
	if file, name := f.line(); file == "" || !envVar(name) {
		return errors.New("--env <文件>:<变量>，如 .env:IR_TOKEN")
	}
	return nil
}

func (f botFile) line() (file, name string) {
	i := strings.LastIndexByte(f.env, ':')
	if i < 0 {
		return "", ""
	}
	return f.env[:i], f.env[i+1:]
}

func (f botFile) where() string {
	if f.into != "" {
		return absPath(f.into)
	}
	file, name := f.line()
	return absPath(file) + " 的 " + name
}

func (f botFile) write(token string) error {
	if f.into == "" {
		file, name := f.line()
		return setEnvLine(file, name, token)
	}
	if err := os.MkdirAll(filepath.Dir(f.into), 0o700); err != nil {
		return err
	}
	return os.WriteFile(f.into, []byte(token+"\n"), 0o600)
}

func absPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// envVar: name may be an environment variable's.
func envVar(name string) bool {
	for i, r := range name {
		if !(r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return name != ""
}

// setEnvLine puts name=value into the .env file at path: the line for name replaced, else added;
// the file kept 0600, as it holds a TOKEN.
func setEnvLine(path, name, value string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	line := name + "=" + value
	var lines []string
	set := false
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		if k, _, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(l), "export "), "="); ok && strings.TrimSpace(k) == name {
			if !set {
				lines, set = append(lines, line), true
			}
			continue
		}
		if l != "" || len(lines) > 0 {
			lines = append(lines, l)
		}
	}
	if !set {
		lines = append(lines, line)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}
