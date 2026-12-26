package api

// A person of this node bound to one of a linked node (docs/link.md "账号绑定"): one person on
// both, its name and face one of the two, its grant on each machine the higher of the two's.

// BindState: sent, asked there by the login here (待确认); bound.
type BindState string

const (
	BindSent  BindState = "sent"
	BindBound BindState = "bound"
)

// Bind is one pair, carried as "binds" (Binds): every caller has the bound ones, a login its own
// sent one too. Here "<self>/<login>", There "<peer>/<login>"; Peer the other node (its name here
// PeerName); NameNode, FaceNode: whose name and face the pair shows (a node ID of the two), Name
// and Avatar that name and face; GitHubNode whose GitHub account it acts by ("" not chosen); HereName, ThereName, HereAvatar, ThereAvatar each login's own.
type Bind struct {
	Here        string    `json:"here"`
	There       string    `json:"there"`
	Peer        string    `json:"peer"`
	PeerName    string    `json:"peerName"`
	State       BindState `json:"state"`
	Via         string    `json:"via,omitempty"`
	NameNode    string    `json:"nameNode,omitempty"`
	FaceNode    string    `json:"faceNode,omitempty"`
	GitHubNode  string    `json:"githubNode,omitempty"`
	LooksAt     int64     `json:"looksAt,omitempty"`
	Name        string    `json:"name"`
	Avatar      string    `json:"avatar,omitempty"`
	HereName    string    `json:"hereName"`
	ThereName   string    `json:"thereName"`
	HereAvatar  string    `json:"hereAvatar,omitempty"`
	ThereAvatar string    `json:"thereAvatar,omitempty"`
}

// Binds is the carried state "binds".
type Binds struct {
	Binds []Bind `json:"binds"`
}

// NewBind is POST /v1/internal/binds: the caller asks There, a login of a linked node, to be bound
// to it (asked there, in its 请求).
type NewBind struct {
	There string `json:"there"`
}

// BindLooks is PUT /v1/internal/binds/looks: whose name and face the caller's bound set shows
// (a node ID of the set; "" as it is), and whose GitHub account the pair with There acts by.
type BindLooks struct {
	There      string `json:"there,omitempty"`
	NameNode   string `json:"nameNode,omitempty"`
	FaceNode   string `json:"faceNode,omitempty"`
	GitHubNode string `json:"githubNode,omitempty"`
}

// BindEdge is one direct bound pair of the reporting node's own login Here ("<node>/<login>")
// with There ("<other>/<login>"), told to linked peers (PeerBind Op "edges") so a node linked
// to both ends verifies the edge from both and closes the person's bound set.
type BindEdge struct {
	Here       string `json:"here"`
	There      string `json:"there"`
	Name       string `json:"name,omitempty"`
	Avatar     string `json:"avatar,omitempty"`
	NameNode   string `json:"nameNode,omitempty"`
	FaceNode   string `json:"faceNode,omitempty"`
	GitHubNode string `json:"githubNode,omitempty"`
	LooksAt    int64  `json:"looksAt,omitempty"`
}

// BindGitHub is GET /v1/internal/binds/github?there=: the GitHub account of each login of the
// caller's pair with there (or of an ask between them), as kept at its node now; none: not there.
// Two that differ need one chosen (NeedAnswer.GitHubNode, BindLooks.GitHubNode).
type BindGitHub struct {
	Here  *GitHubBinding `json:"here,omitempty"`
	There *GitHubBinding `json:"there,omitempty"`
}

// BindChange is how one login's tier changes on one machine as a pair is bound: the machine's
// node name, the login's name, its tier before and after (access.Tier).
type BindChange struct {
	Node string `json:"node"`
	Who  string `json:"who"`
	From string `json:"from"`
	To   string `json:"to"`
}

// BindNeed is a link_bind need's (Need.Bind): the login there (There, its Name and Avatar, its
// node's name Node, its Tier there), the login asked here (Here, HereName, HereAvatar, HereTier),
// and each machine whose tier changes.
type BindNeed struct {
	There      string       `json:"there"`
	Name       string       `json:"name"`
	Avatar     string       `json:"avatar,omitempty"`
	Node       string       `json:"node"`
	Tier       string       `json:"tier"`
	Here       string       `json:"here"`
	HereName   string       `json:"hereName"`
	HereAvatar string       `json:"hereAvatar,omitempty"`
	HereNode   string       `json:"hereNode"`
	HereTier   string       `json:"hereTier"`
	Changes    []BindChange `json:"changes"`
}

// PeerBind is POST /v1/internal/link/binds, between two linked nodes, as the login From of the
// calling node (its login there): Op ask (From asks To, a login here, to be bound: Name, Tier at
// its node, Changes the tier changes there), yes, no (To answered From's ask), drop (unbound),
// looks (NameNode, FaceNode set; GitHubNode, with yes too, where one was chosen); at (a message Seq of Channel, as the receiver keys it, names the
// pair: Everyone, by @全体成员), read (the pair read Channel up to Seq), places (the computers at
// From's node that are To's to use changed: From its pair there, or that node where it has none).
type PeerBind struct {
	Channel  string       `json:"channel,omitempty"`
	Seq      int64        `json:"seq,omitempty"`
	Everyone bool         `json:"everyone,omitempty"`
	Op       string       `json:"op"`
	From     string       `json:"from"`
	To       string       `json:"to"`
	Name     string       `json:"name,omitempty"`
	Tier     string       `json:"tier,omitempty"`
	Changes  []BindChange `json:"changes,omitempty"`
	NameNode string       `json:"nameNode,omitempty"`
	FaceNode string       `json:"faceNode,omitempty"`
	// GitHubNode is left out where none is chosen: an Iridium before it refuses the field.
	GitHubNode string `json:"githubNode,omitempty"`
	// Edges: Op "edges" alone, the direct bound pairs of the sending node's own logins.
	Edges []BindEdge `json:"edges,omitempty"`
}
