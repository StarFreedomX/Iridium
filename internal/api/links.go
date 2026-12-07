package api

// ServerLink is a Link from this Iridium out to another one, B (docs/link.md), as listed (GET
// /v1/internal/serverlinks, and Apps.Links): never its TOKEN.
type ServerLink struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	URL     string            `json:"url"`
	Offered []ServerLinkOffer `json:"offered"`
	// App: B as an app here (its logins: who spoke there); "" none yet.
	App string `json:"app,omitempty"`
	// Connected: its event stream to B is up now; Error: why the last try failed.
	Connected bool   `json:"connected"`
	Error     string `json:"error,omitempty"`
	// Pairing: it has no TOKEN yet: "asking" (B not asked yet), "pending" (a person at B is to
	// allow it: Code is what both sides show), "denied", "expired", "refused" (Error says why).
	Pairing string `json:"pairing,omitempty"`
	Code    string `json:"code,omitempty"`
	// Refusal: B's code for a pairing it refused ("name_taken": As is another's there).
	Refusal string `json:"refusal,omitempty"`
	// As: this Iridium's name at B, what it pairs by.
	As string `json:"as,omitempty"`
	// Taken: B is no app here yet, Name being another app's here (one a link removed left, say):
	// never taken over; that app renamed or removed, B is made at the next dial.
	Taken bool `json:"taken,omitempty"`
	// Groups: the folder groups shared with B (docs/link.md "共享"): B lists the channels in
	// them and reads them, read only; none at first.
	Groups []int64 `json:"groups"`
}

// ServerLinkOffer is an agent offered to B: a login of this Iridium's app there (Login: its ID
// there), answered here by a kind of agent (never a role: kumo, 2026-12-06), working
// in Cwd ("" the channel's own folder). State, how the login stands at B: "ok" approved,
// "pending" waiting for a person there, "" not asked yet, else why it failed.
type ServerLinkOffer struct {
	Login string `json:"login"`
	Agent Agent  `json:"agent,omitempty"`
	Cwd   string `json:"cwd,omitempty"`
	State string `json:"state,omitempty"`
}

// NewServerLink is POST /v1/internal/serverlinks: B's address (URL) and what is offered there.
// Token, the TOKEN of an app made at B by hand; none, it pairs at B: a person there allows it by
// the code both sides show, named As there ("" this Iridium's own name).
type NewServerLink struct {
	Name    string            `json:"name,omitempty"`
	URL     string            `json:"url"`
	Token   string            `json:"token,omitempty"`
	As      string            `json:"as,omitempty"`
	Offered []ServerLinkOffer `json:"offered"`
	// Groups: the folder groups shared with B (ServerLink.Groups).
	Groups []int64 `json:"groups,omitempty"`
}

// ServerLinkPatch is PATCH /v1/internal/serverlinks/{id}: what is changed of a link (absent:
// as it is).
type ServerLinkPatch struct {
	Groups *[]int64 `json:"groups,omitempty"`
}

// SharedGroup is a folder group another Iridium shares here: its ID there, its name.
type SharedGroup struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Shared is what an Iridium shares with another over a Link (docs/link.md "共享"): the folder
// groups shared, and the channels in them (rows of its list, as much as a reader needs: never a
// folder of its own). App, Name, Online: which Iridium (GET internal/shared): as an app here.
type Shared struct {
	App      string        `json:"app,omitempty"`
	Name     string        `json:"name,omitempty"`
	Online   bool          `json:"online,omitempty"`
	Groups   []SharedGroup `json:"groups"`
	Sessions []Session     `json:"sessions"`
}

// SharedPage is a page of a channel another Iridium shares, read only (GET
// internal/shared/{app}/{id}): its messages in order, oldest first; More, older ones there
// (asked for by before: the Seq of the oldest here). ID: the channel's whole ID there (it may be
// asked for by the start of it).
type SharedPage struct {
	ID       string          `json:"id,omitempty"`
	Messages []SharedMessage `json:"messages"`
	More     bool            `json:"more"`
}

// SharedMessage is one message of a shared channel: who said it (Agent the kind of agent, if one
// did; none, a person), its words, when (ms).
type SharedMessage struct {
	Seq   int64  `json:"seq"`
	Who   string `json:"who"`
	Agent Agent  `json:"agent,omitempty"`
	Text  string `json:"text"`
	At    int64  `json:"at"`
	// Files: the file links its words name (ir:<id>), each as a reply's Files has it; read at
	// GET internal/shared/{node}/{channel}/files/{ref}.
	Files []FileRef `json:"files,omitempty"`
}

// SharedSay is a message said in a shared channel from the Iridium it is shared with (POST
// internal/shared/{node}/{id}, docs/link.md "共享"): its words, the message it answers (0:
// none), who says it there (Who its name; Login its ID there: a person's login, or
// "agent:<session>" for an agent; Agent its kind, "" a person). Seen: for an agent, the newest
// message of the channel it has read there (0: none, or a person's).
type SharedSay struct {
	Text  string `json:"text"`
	Quote int64  `json:"quote,omitempty"`
	Who   string `json:"who"`
	Login string `json:"login"`
	Agent Agent  `json:"agent,omitempty"`
	Seen  int64  `json:"seen,omitempty"`
}

// SharedSaid answers a SharedSay: Seq, the message's number there; Behind, an agent's refused
// for what it has not read (nothing said). Missed: what it had not read of the channel (the
// newest page of it at most), given with the answer either way.
type SharedSaid struct {
	Seq    int64           `json:"seq,omitempty"`
	Behind bool            `json:"behind,omitempty"`
	Missed []SharedMessage `json:"missed,omitempty"`
}

// SharedSend is what POST internal/shared/{node}/{id} takes: the words, the message they answer.
type SharedSend struct {
	Text  string `json:"text"`
	Quote int64  `json:"quote,omitempty"`
}
