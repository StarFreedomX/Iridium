// Package sessions is what the server asks of one agent session, wherever it is: this Iridium's
// own (session.Manager), or another's over a link. The server holds a Sessions and never asks
// which: the one place that decides is what is given it.
package sessions

import (
	"context"

	"github.com/kumoSleeping/iridium/internal/agent"
	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/ctx/assemble"
	"github.com/kumoSleeping/iridium/internal/session"
)

// Sessions is every operation on one session, by its ID (a card's names its session).
type Sessions interface {
	// Reading it.
	State(id string) (*api.SessionState, error)
	// End is how far its record goes now, read now; State's End is as last looked at, which
	// lags what its agent wrote since (a live one's is looked at now and then).
	End(id string) (int64, error)
	// Where is its row, cheaply (no record read): whether there is one, whose, where.
	Where(id string) (api.Session, bool)
	Messages(id string, before, after int64) (api.MessagePage, error)
	Raw(id string, before, after int64) (api.MessagePage, error)
	Full(id, at string) (string, error)
	Image(ctx context.Context, id, at string, n int) (name string, data []byte, err error)
	InTurn(id string) (in, known bool)
	AskKind(id, request string) string
	IsCommand(id, text string) bool
	RunsItself(id, text string) bool
	SessionPresets(ctx context.Context, id string) (api.Presets, error)
	// File is a file its record names (ref, as the page has it): what it is, and its bytes
	// (at most MaxFile). What an Iridium from before FileRead answers: ReadFile reads it.
	File(ctx context.Context, id, ref string) (api.FileRef, []byte, error)
	// FileRead is File in pieces: what the file is, and at most length bytes (MaxFolderRead) of
	// it from offset, fewer at its end; a file of any size (ReadFile).
	FileRead(ctx context.Context, id, ref string, offset, length int64) (api.FileRef, []byte, error)
	// Upload puts a file, name and its bytes (at most MaxFile), into its uploads where it runs,
	// as its page's upload does (files.Service.UploadDir): what it is there, its path there. A
	// file of a channel's given to an agent another Iridium runs (docs/link.md "会话接口"). What
	// an Iridium from before UploadPart answers: PutFile puts one.
	Upload(ctx context.Context, id, name string, data []byte) (api.FileRef, error)
	// UploadPart is Upload in pieces, as the page's upload is (files.Service CreateUpload, Put,
	// Complete): data (at most MaxFolderRead) at offset of a file named name of size bytes.
	// upload "" begins one, its ID in what it gives; the last piece, given sum (its sha256, hex),
	// ends it, what it is there in its File. As large as an upload there may be (PutFile).
	UploadPart(ctx context.Context, id, upload, name string, size, offset int64, data []byte, sum string) (api.Upload, error)
	// Quota is the account its agent runs under where it runs: its windows or balance as last
	// read (refresh: read now first, at most 20 s); nil, none read.
	Quota(ctx context.Context, id string, refresh bool) (*api.AgentQuota, error)
	// Usage is the tokens used where its agent runs, as GET internal/usage has them, its days
	// and buckets as ask says: there, those of the sessions run for the one it runs for
	// (another Iridium: its own alone), else those at the computer it runs at.
	Usage(ctx context.Context, id string, ask UsageAsk) (api.Usage, error)

	// Speaking to it, its queue, its turn.
	// SendAs gives it text under input id want ("": one is made) for call: the channel's message
	// that woke it and where (session.Call; its From the words' source tag).
	SendAs(ctx context.Context, id, want, text string, call session.Call, steer bool, images ...agent.Image) (input string, queued bool, err error)
	SendIfRunning(ctx context.Context, id, want string, line assemble.Injection) (bool, error)
	EditQueued(id, input, text string) error
	DeleteQueued(id, input string) error
	Requeue(ctx context.Context, id string, inputs []string) error
	Continue(ctx context.Context, id string) error
	Steer(ctx context.Context, id, input string) error
	Interrupt(ctx context.Context, id string) error
	Stop(ctx context.Context, id string) error
	StopTask(ctx context.Context, id, task string) error
	Answer(ctx context.Context, id string, a api.Answer) error
	AnswerCard(ctx context.Context, a api.CardAnswer) error
	Press(ctx context.Context, id, from, button string, u session.PressUser) (app string, err error)

	// Its settings.
	SetModel(ctx context.Context, id, model string) error
	SetEffort(ctx context.Context, id, effort string) error
	SetPreset(ctx context.Context, id, preset string) error
	SetUltracode(ctx context.Context, id string, on bool) error

	// Its owner's alone: never asked over a link.
	SetMode(ctx context.Context, id, mode string) error
	Rules(id string) ([]api.AllowRule, error)
	ClearRules(id string) error
	Shell(ctx context.Context, id, line, cwd string) (api.ShellStarted, error)
	AskApproval(ctx context.Context, id, reason string) (api.ApprovalState, error)

	// Watch is told every notice of every session from now on, in order per session.
	Watch(f func(session.Notice))
}

// UsageAsk is what Usage is asked for: the last Days days (1 to 366), By as GET internal/usage
// takes it ("": by day; hour, weekhour).
type UsageAsk struct {
	Days int    `json:"days"`
	By   string `json:"by,omitempty"`
}

// MaxFile is the most of a file File gives, or Upload takes: the file whole, in one call, as an
// Iridium from before FileRead and UploadPart has them.
const MaxFile = 32 << 20
