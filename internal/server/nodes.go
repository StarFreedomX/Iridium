package server

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/kumoSleeping/iridium/internal/api"
	"github.com/kumoSleeping/iridium/internal/gate"
	"github.com/kumoSleeping/iridium/internal/place"
	"github.com/kumoSleeping/iridium/internal/session"
)

// Nodes and computers by name (docs/node.md "名字"): what is kept is an ID, a name is what a
// person or an agent writes. A node is an Iridium: this one ("" here; its reserved names,
// place.HostNames, and its own name), or another linked to it (an app here of type iridium). A
// computer is a person's machine joined to this one (an app of type computer), or this node's own.
// Names are unique among the nodes and the computers (both are apps; gate.Config.NodeName), and an
// old name still finds its app (gate.Endpoint.Aliases), the answers saying the name it has now.
// The Ir a call reaches resolves the names in it.

var (
	errNoNode = errors.New("no such node")
	// errNoComputer: no computer by that name or ID.
	errNoComputer = errors.New("no such computer")
	// errOffline: the computer or node is not connected now (409 offline).
	errOffline = errors.New("not connected")
)

// Node kinds (api.Node.Kind).
const (
	nodeSelf = "self"
	nodeLink = "link"
)

// isSelf: ref names this node: "", one of its reserved names, or its own name.
func (s *Server) isSelf(ref string) bool {
	ref = strings.TrimSpace(ref)
	return ref == "" || place.IsHost(ref) || gate.NameKey(ref) == gate.NameKey(s.ownName())
}

// isNode: app info is another Iridium linked to this one.
func isNode(info gate.EndpointInfo) bool {
	return info.Kind == gate.KindChannel && info.Type == linkAppType
}

// isNodeApp: app id is another Iridium linked here.
func (s *Server) isNodeApp(id string) bool {
	info, ok := s.gate().Endpoint(id)
	return ok && isNode(info)
}

// nodeRef is the node ref names: "" this one, else the app ID of another Iridium linked here;
// errNoNode for none.
func (s *Server) nodeRef(ref string) (string, error) {
	if s.isSelf(ref) {
		return "", nil
	}
	if info, ok := s.gate().FindAppWhere(strings.TrimSpace(ref), isNode); ok {
		return info.ID, nil
	}
	return "", fmt.Errorf("%w: %s (GET internal/nodes lists them)", errNoNode, ref)
}

// computerRef is the computer ref names: "" this node's own, else a computer's app ID;
// errNoComputer for none (another node is no computer: its folders are not reached from here).
func (s *Server) computerRef(ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if id, ok := s.findComputer(ref); ok {
		return id, nil
	}
	if s.isSelf(ref) {
		return "", nil
	}
	info, ok := s.gate().FindApp(ref)
	switch {
	case ok && isNode(info):
		return "", fmt.Errorf("%w: %s is a node, another Iridium: write @%s", errNoComputer, info.Name, info.Name)
	case ok:
		return "", fmt.Errorf("%w: %s is an app, no computer", errNoComputer, info.Name)
	}
	return "", fmt.Errorf("%w: %s", errNoComputer, ref)
}

// computerInfo is the computer ref names (its ID, name or an old name) among the computers alone
// (a node or an app may have its name: kumo #4310).
func (s *Server) computerInfo(ref string) (gate.EndpointInfo, bool) {
	return s.gate().FindAppWhere(strings.TrimSpace(ref), s.isComputer)
}

// findComputer is the computer ref names (its ID, name or an old name), among the computers
// alone: paired as one, or its executor seen or connected; or an executor connected by an ID the
// gate has no app of (tests, the dsh plugin's).
func (s *Server) findComputer(ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", false
	}
	if info, ok := s.gate().FindAppWhere(ref, func(info gate.EndpointInfo) bool {
		return s.isComputer(info) || s.Remote != nil && s.Remote.Find(info.ID) != nil
	}); ok {
		return info.ID, true // its executor seen, though not paired as a computer (tests, the dsh plugin's)
	}
	if s.Remote != nil {
		if mc := s.Remote.Find(ref); mc != nil {
			return mc.ID(), true
		}
	}
	return "", false
}

// Place kinds (placeRef).
type placeKind int

const (
	placeHere     placeKind = iota // this node ("")
	placeComputer                  // a computer's app here
	placeNode                      // another Iridium linked here: what it shares (Server.nodeFolder)
	placeCaller                    // a computer of the Iridium that called the caller's turn (callerFiles)
)

// placeRef is the place ref names for c (docs/node.md "名字"; kumo, 2026-12-09:
// computer@node), the one resolver of them, and its kind: "" this node's host, a computer's app
// ID (computerRef), another Iridium linked here (its app ID), whose files are those of the
// groups it shares, or, in a turn another Iridium called (calledAt), a place there, as
// <computer>@<node> (placeCaller; its host @<node>), for that one to decide. The computer is
// looked up among that node's computers alone, the node among the nodes alone; a name on the
// wrong side, or written as before (host:, <node>:), says what to write. What it answers it takes
// again as it is (an app's ID too). An agent another Iridium runs (viaLink) has its own place
// there, not here.
func (s *Server) placeRef(c caller, ref string) (string, placeKind, error) {
	ref = strings.TrimSpace(ref)
	if s.viaLink(c) && ref == c.via { // no prefix (ownPlace)
		return "", placeComputer, fmt.Errorf("%w: a path of its own is read where it runs; here, one at a computer (<computer>:<path>, @%s:<path> its host). %s", session.ErrBadRequest, s.ownName(), s.termPlaces(c))
	}
	if ref == "" {
		return "", placeHere, nil
	}
	comp, node, at := place.Ref(ref)
	if !at {
		// An app's ID, as answered: a node's too.
		if info, ok := s.gate().Endpoint(ref); ok && isNode(info) {
			return info.ID, placeNode, nil
		}
		id, err := s.computerHere(ref)
		return id, placeComputer, err
	}
	// The node: the one that called c's turn, another, or here (none, this one's name or an old
	// one of it: isSelf).
	if ir := s.calledAt(c); ir != "" && s.isCallerNode(ir, node) {
		return place.At(comp, s.nodeOf(ir)), placeCaller, nil
	}
	id, err := s.nodeRef(node)
	if err != nil {
		if cid, cerr := s.computerRef(node); cerr == nil && cid != "" {
			return "", placeComputer, fmt.Errorf("%w: %s is a computer: write %s", errNoNode, node, node)
		}
		return "", placeNode, err
	}
	if id == "" {
		if comp == "" {
			return "", placeHere, nil
		}
		id, err := s.computerHere(comp)
		return id, placeComputer, err
	}
	if comp != "" {
		return "", placeNode, fmt.Errorf("%w: %s is %s's: another Iridium's computers are reached in a turn its people called; here, what it shares (@%s:<path>)", errNoComputer, ref, s.nodeName(id), s.nodeName(id))
	}
	return id, placeNode, nil
}

// computerHere is the computer here name names, written where a computer is: one by that name
// first (a computer's name is unique among computers alone: one may share a node's, kumo #4310),
// else what notComputer says of a node's name, else computerRef's answer.
func (s *Server) computerHere(name string) (string, error) {
	if id, ok := s.findComputer(name); ok {
		return id, nil
	}
	if err := s.notComputer(name); err != nil {
		return "", err
	}
	return s.computerRef(name)
}

// notComputer: name, written where a computer is, is a node: a host's reserved name or this
// node's name (the old "host:"), another node's (the old "<node>:"); the error says what to write.
// Old forms have no meaning now: what was stored so is rewritten by an upgrade step.
func (s *Server) notComputer(name string) error {
	node := ""
	if name != "" && s.isSelf(name) {
		node = s.ownName()
	} else if info, ok := s.gate().FindAppWhere(name, isNode); ok {
		node = info.Name
	}
	if node == "" {
		return nil
	}
	return place.OldForm(name, node)
}

// ownPlace is the computer a place written without a prefix is at for c: where its ir came from
// (caller.via: its computer's executor, or another Iridium that runs it, none here), its
// session's (an old session run at a computer's executor), the computer's own (ir there with its
// TOKEN), else this node's ("").
func (s *Server) ownPlace(c caller) string {
	if c.via != "" {
		return c.via
	}
	if m, _, ok := s.base(c); ok {
		return m
	}
	if info, ok := s.gate().Endpoint(c.App); ok && c.App != "" && !c.Host() && s.isComputer(info) {
		return info.ID
	}
	return ""
}

// placeOf is p as written (<place>:<path>, or a path at c's own place) split into its place
// (placeRef) and the path there.
func (s *Server) placeOf(c caller, p string) (computer, path string, err error) {
	name, path, ok := place.Split(p)
	if !ok {
		return s.ownPlace(c), p, nil
	}
	computer, _, err = s.placeRef(c, name)
	return computer, path, err
}

// nodeName is node id ("" this one) as answers name it: its name now.
func (s *Server) nodeName(id string) string {
	if id == "" {
		return s.ownName()
	}
	if info, ok := s.gate().Endpoint(id); ok && info.Name != "" {
		return info.Name
	}
	return id
}

// ambiguous answers err when it is a name more than one app has (gate.Resolve); false otherwise.
func ambiguous(w http.ResponseWriter, err error) bool {
	if !errors.As(err, new(*gate.AmbiguousError)) {
		return false
	}
	refuse(w, http.StatusUnprocessableEntity, "ambiguous_name", err.Error())
	return true
}

// placeError answers a name that resolved to nothing, or a place not reached now; false for any
// other error, left to the caller.
func placeError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, errNoNode):
		refuse(w, http.StatusUnprocessableEntity, "no_such_node", err.Error())
	case errors.Is(err, errNoComputer):
		refuse(w, http.StatusUnprocessableEntity, "no_such_computer", err.Error())
	case errors.Is(err, errOffline):
		refuse(w, http.StatusConflict, "offline", err.Error())
	case errors.As(err, new(*gate.AmbiguousError)):
		refuse(w, http.StatusUnprocessableEntity, "ambiguous_name", err.Error())
	case errors.Is(err, place.ErrOldForm):
		refuse(w, http.StatusUnprocessableEntity, "bad_place", err.Error())
	default:
		return false
	}
	return true
}

// nodes is GET /v1/internal/nodes: this node first, then each Iridium linked here (docs/node.md
// "接口").
func (s *Server) nodes(w http.ResponseWriter, r *http.Request) {
	out := []api.Node{{ID: "", Name: s.ownName(), Kind: nodeSelf, Online: true, Aliases: slices.Clone(place.HostNames)}}
	var links []api.Node
	// A guest (or an agent of a guest's turn) uses no other Iridium: none listed to it.
	guest := func() bool { c := callerOf(r); return c.Web() && !s.nonGuest(c) }()
	for _, e := range s.gate().Access().Endpoints {
		if !isNode(e) || guest {
			continue
		}
		links = append(links, api.Node{ID: e.ID, Name: e.Name, Kind: nodeLink, Online: s.far.Remote(e.ID).Online(), Aliases: e.Aliases})
	}
	slices.SortFunc(links, func(a, b api.Node) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	reply(w, http.StatusOK, append(out, links...))
}
