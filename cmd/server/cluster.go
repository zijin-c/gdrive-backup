package main

// High availability: several panels, one of them active.
//
// The active panel does all the work. Standby panels copy its state every few seconds and forward
// every request to it, so any address works at any time. When the active panel disappears a standby
// takes over, but only after asking the agents: two panels that merely lost sight of each other must
// not both start running backups. Every takeover raises the term; the panel with the higher term
// wins, so an old primary that comes back turns into a standby.
//
// Panels authenticate to each other with a shared secret and encrypt what they exchange with it,
// because the state contains credentials and nodes may only be reachable over plain HTTP.

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"gbackup/internal/proto"
)

const (
	clusterAuthHeader   = "X-GB-Cluster"
	clusterClientHeader = "X-GB-Client" // real client address, set by a standby that forwards a request
	maxClockSkew        = 5 * time.Minute
	maxClusterBody      = 256 << 20
)

type cluster struct {
	s      *Server
	url    string // address of this panel, as the others reach it
	secret string
	key    []byte
	boot   string // distinguishes revisions of different processes
	client *http.Client
	proxy  *httputil.ReverseProxy

	interval  time.Duration // between two rounds of pings
	failAfter time.Duration // how long the active panel must be gone before a takeover
	stagger   time.Duration // extra wait per standby, so two of them don't take over at once
	voteTTL   time.Duration

	op sync.Mutex // serializes rounds, takeovers and handovers; taken before mu

	mu         sync.Mutex // may be held when taking Store.mu, never the other way round
	peers      []string   // addresses of the other panels
	member     bool       // this panel is on the cluster's list
	active     bool
	term       int64
	synced     bool // holds a complete copy of the cluster's state
	leader     string
	leaderSeen time.Time
	lastSync   time.Time
	syncErr    string
	syncedRev  string
	waiting    string // why a due takeover is not happening
	nodes      map[string]*nodeView
	votes      map[string]agentVote
	logsDone   map[string]bool
	logsAt     time.Time
}

type nodeView struct {
	nodePing
	seen    time.Time
	err     string
	alerted bool
}

type agentVote struct {
	at         time.Time
	seesActive bool
}

type nodePing struct {
	URL     string `json:"url"`
	Active  bool   `json:"active"`
	Term    int64  `json:"term"`
	Rev     string `json:"rev"`
	Version string `json:"version"`
	Synced  int64  `json:"synced"` // seconds since the last sync, -1 = never
	Commit  string `json:"commit"` // empty for local builds and before 1.3.0
	Stamp   int64  `json:"stamp"`
	Note    string `json:"note"` // about updating
}

type clusterFile struct {
	Active bool  `json:"active"`
	Term   int64 `json:"term"`
	Synced bool  `json:"synced"`
}

func normURL(u string) string { return strings.TrimRight(strings.TrimSpace(u), "/") }

// newCluster reads the GB_* cluster settings. It returns nil when no peers are configured.
func newCluster(s *Server) (*cluster, error) {
	var peers []string
	self := normURL(os.Getenv("GB_NODE_URL"))
	for _, p := range strings.FieldsFunc(os.Getenv("GB_PEERS"), func(r rune) bool { return r == ',' || r == ' ' }) {
		if p = normURL(p); p != "" && p != self && !slices.Contains(peers, p) {
			peers = append(peers, p)
		}
	}
	if len(peers) == 0 {
		return nil, nil
	}
	for _, u := range append([]string{self}, peers...) {
		if p, err := url.Parse(u); err != nil || p.Host == "" || (p.Scheme != "http" && p.Scheme != "https") {
			return nil, fmt.Errorf("GB_NODE_URL 和 GB_PEERS 需要是完整地址（http:// 或 https:// 开头），收到 %q", u)
		}
	}
	secret := os.Getenv("GB_CLUSTER_SECRET")
	if len(secret) < 16 {
		return nil, errors.New("GB_CLUSTER_SECRET 至少 16 位，并且所有面板必须一致")
	}
	key := sha256.Sum256([]byte("gbackup-cluster\x00" + secret))
	c := &cluster{
		s: s, url: self, peers: peers, member: true, secret: secret, key: key[:], boot: newID(4),
		client:   &http.Client{Timeout: 60 * time.Second},
		interval: 3 * time.Second, failAfter: 45 * time.Second, stagger: 20 * time.Second, voteTTL: 35 * time.Second,
		nodes: map[string]*nodeView{}, votes: map[string]agentVote{}, logsDone: map[string]bool{},
		leaderSeen: time.Now(),
	}
	c.proxy = c.newProxy()

	var f clusterFile
	b, err := os.ReadFile(c.file())
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &f); err != nil {
			return nil, fmt.Errorf("%s: %v", c.file(), err)
		}
	case os.IsNotExist(err):
		switch os.Getenv("GB_CLUSTER_ROLE") {
		case "primary":
			f = clusterFile{Active: true, Term: 1, Synced: true}
		case "standby":
		default:
			return nil, errors.New("首次启用集群时要设置 GB_CLUSTER_ROLE：现有的主面板填 primary，其他面板填 standby")
		}
	default:
		return nil, err
	}
	c.active, c.term, c.synced = f.Active, f.Term, f.Synced
	if c.active { // the address of this panel may have been changed in GB_NODE_URL
		s.st.mu.Lock()
		if n := s.st.S.Nodes; len(n) > 0 && !slices.Contains(n, self) {
			s.st.S.Nodes = append(n, self)
			s.st.Save()
		}
		s.st.mu.Unlock()
	}
	c.applyNodes()
	return c, nil
}

// applyNodes takes over the list of panels from the shared state, if there is one.
func (c *cluster) applyNodes() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.s.st.mu.Lock()
	nodes := slices.Clone(c.s.st.S.Nodes)
	c.s.st.mu.Unlock()
	if len(nodes) == 0 {
		return
	}
	c.member = slices.Contains(nodes, c.url)
	c.peers = slices.DeleteFunc(nodes, func(u string) bool { return u == c.url })
	for u := range c.nodes {
		if !slices.Contains(c.peers, u) {
			delete(c.nodes, u)
		}
	}
}

// setNodes changes the list of panels. Only the active panel may; the others get it with the state.
func (c *cluster) setNodes(change func([]string) []string) error {
	c.op.Lock()
	defer c.op.Unlock()
	if !c.s.active() {
		return errors.New("主面板刚刚发生切换，请重试")
	}
	nodes := change(c.urls())
	c.s.st.mu.Lock()
	c.s.st.S.Nodes = nodes
	c.s.st.Save()
	c.s.st.mu.Unlock()
	c.applyNodes()
	return nil
}

func (c *cluster) file() string { return filepath.Join(c.s.dataDir, "cluster.json") }

func (c *cluster) saveLocked() {
	b, _ := json.Marshal(clusterFile{Active: c.active, Term: c.term, Synced: c.synced})
	tmp := c.file() + ".tmp"
	err := os.WriteFile(tmp, b, 0o600)
	if err == nil {
		err = os.Rename(tmp, c.file())
	}
	if err != nil {
		log.Printf("cluster: %v", err)
	}
}

// active reports whether this panel is in charge. Always true without a cluster.
func (s *Server) active() bool {
	if s.cluster == nil {
		return true
	}
	s.cluster.mu.Lock()
	defer s.cluster.mu.Unlock()
	return s.cluster.active
}

// urls lists every panel of the cluster, nil without one.
func (c *cluster) urls() []string {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string{c.url}, c.peers...)
}

func (c *cluster) run() {
	for {
		time.Sleep(c.interval)
		c.round()
	}
}

// ---------- authentication and encryption between panels ----------

func (c *cluster) mac(ts, nonce, method, uri, client string) string {
	h := hmac.New(sha256.New, c.key)
	fmt.Fprintf(h, "%s\n%s\n%s\n%s\n%s", ts, nonce, method, uri, client)
	return hex.EncodeToString(h.Sum(nil))
}

func (c *cluster) sign(r *http.Request, client string) (nonce string) {
	ts, nonce := strconv.FormatInt(time.Now().Unix(), 10), newID(12)
	r.Header.Set(clusterAuthHeader, ts+":"+nonce+":"+c.mac(ts, nonce, r.Method, r.URL.RequestURI(), client))
	return nonce
}

func (c *cluster) verify(r *http.Request) (nonce string, err error) {
	parts := strings.Split(r.Header.Get(clusterAuthHeader), ":")
	if len(parts) != 3 {
		return "", errors.New("缺少集群签名")
	}
	want := c.mac(parts[0], parts[1], r.Method, r.URL.RequestURI(), r.Header.Get(clusterClientHeader))
	if !hmac.Equal([]byte(want), []byte(parts[2])) {
		return "", errors.New("集群密钥不一致，请检查 GB_CLUSTER_SECRET")
	}
	ts, _ := strconv.ParseInt(parts[0], 10, 64)
	if d := time.Since(time.Unix(ts, 0)); d > maxClockSkew || d < -maxClockSkew {
		return "", errors.New("两台面板的系统时间相差超过 5 分钟，请先同步时间")
	}
	return parts[1], nil
}

func (c *cluster) aead() cipher.AEAD {
	b, _ := aes.NewCipher(c.key)
	g, _ := cipher.NewGCM(b)
	return g
}

// reply encrypts v and binds it to the nonce of the request, so an old answer can't be replayed.
func (c *cluster) reply(w http.ResponseWriter, nonce string, v any) {
	b, _ := json.Marshal(v)
	g := c.aead()
	iv := make([]byte, g.NonceSize())
	rand.Read(iv)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Write(g.Seal(iv, iv, b, []byte(nonce)))
}

func (c *cluster) call(ctx context.Context, method, target string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		return err
	}
	nonce := c.sign(req, "")
	resp, err := c.client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxClusterBody))
	if err != nil {
		return err
	}
	if resp.StatusCode != 200 {
		var e struct{ Error string }
		if json.Unmarshal(b, &e) == nil && e.Error != "" {
			return errors.New(e.Error)
		}
		return fmt.Errorf("返回 %s，请确认地址是 GBackup 面板并且已启用集群", resp.Status)
	}
	g := c.aead()
	if len(b) < g.NonceSize() {
		return errors.New("返回内容不完整")
	}
	plain, err := g.Open(nil, b[:g.NonceSize()], b[g.NonceSize():], []byte(nonce))
	if err != nil {
		return errors.New("返回内容校验失败")
	}
	return json.Unmarshal(plain, out)
}

// ---------- the periodic round ----------

func (c *cluster) round() {
	c.op.Lock()
	defer c.op.Unlock()
	best := c.pingAll()

	c.mu.Lock()
	if c.active {
		top := c.term
		for _, n := range c.nodes {
			top = max(top, n.Term)
		}
		// Another panel took over while we were away. On a tie the lower address wins.
		if top > c.term || (best != nil && best.Term == c.term && best.URL < c.url) {
			c.stepDownLocked(best, top)
		}
		c.mu.Unlock()
		if c.s.active() {
			c.alertPeers()
			return
		}
	} else {
		c.mu.Unlock()
	}
	c.s.follow(best)

	c.mu.Lock()
	if best != nil && best.Term >= c.term {
		c.leader, c.leaderSeen, c.waiting = best.URL, time.Now(), ""
		if best.Term != c.term {
			c.term = best.Term
			c.saveLocked()
		}
		stale := best.Rev != c.syncedRev
		c.mu.Unlock()
		if stale {
			c.sync()
		} else {
			c.mu.Lock()
			c.lastSync = time.Now()
			c.mu.Unlock()
		}
		c.syncLogs()
		return
	}
	ok, why := c.mayTakeOverLocked()
	c.waiting = why
	c.mu.Unlock()
	if ok {
		log.Printf("cluster: 主面板 %s 失联，接管", c.leader)
		c.promote(true)
	}
}

// pingAll asks every peer for its role and returns the active one with the highest term, if any.
func (c *cluster) pingAll() *nodePing {
	type result struct {
		peer string
		ping nodePing
		err  error
	}
	c.mu.Lock()
	peers := slices.Clone(c.peers)
	c.mu.Unlock()
	ch := make(chan result, len(peers))
	for _, p := range peers {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			r := result{peer: p}
			r.err = c.call(ctx, "GET", p+"/api/cluster/ping", &r.ping)
			r.ping.URL = p
			ch <- r
		}()
	}
	var best *nodePing
	now := time.Now()
	for range peers {
		r := <-ch
		c.mu.Lock()
		n := c.nodes[r.peer]
		if n == nil {
			n = &nodeView{seen: now}
			n.URL = r.peer
			c.nodes[r.peer] = n
		}
		if r.err != nil {
			n.err, n.Active = r.err.Error(), false
		} else {
			n.nodePing, n.seen, n.err = r.ping, now, ""
			if r.ping.Active && (best == nil || r.ping.Term > best.Term || (r.ping.Term == best.Term && r.ping.URL < best.URL)) {
				best = &r.ping
			}
		}
		c.mu.Unlock()
	}
	return best
}

// alertPeers tells the user when the redundancy is gone.
func (c *cluster) alertPeers() {
	c.mu.Lock()
	defer c.mu.Unlock()
	online := 0
	for _, n := range c.nodes {
		if n.err == "" {
			online++
		}
	}
	for _, n := range c.nodes {
		if down := time.Since(n.seen) > 5*time.Minute; down != n.alerted {
			n.alerted = down
			msg := "🟢 备用面板已恢复：" + n.URL
			if down {
				msg = "🟠 备用面板离线超过 5 分钟：" + n.URL + "\n原因：" + n.err
				if online == 0 {
					msg += "\n目前没有可用的备用面板"
				}
			}
			go c.s.notify(msg, false)
		}
	}
}

func (c *cluster) takeoverDelayLocked() time.Duration {
	rank := 0
	for _, p := range c.peers {
		if p != c.leader && p < c.url {
			rank++
		}
	}
	return c.failAfter + time.Duration(rank)*c.stagger
}

const errNotMember = "主面板的列表里没有这台面板，请在「设置 → 高可用」里添加它"

// mayTakeOverLocked decides whether the active panel is really down.
func (c *cluster) mayTakeOverLocked() (bool, string) {
	if !c.synced {
		return false, "还没有从主面板同步过数据"
	}
	if !c.member {
		return false, errNotMember
	}
	if time.Since(c.leaderSeen) < c.takeoverDelayLocked() {
		return false, ""
	}
	lost, sees := 0, 0
	for _, v := range c.votes {
		switch {
		case time.Since(v.at) > c.voteTTL:
		case v.seesActive:
			sees++
		default:
			lost++
		}
	}
	if lost > sees {
		return true, ""
	}
	if sees > 0 {
		return false, fmt.Sprintf("还有 %d 台服务器的 Agent 能连上主面板，可能只是两台面板之间的网络不通", sees)
	}
	c.s.st.mu.Lock()
	defer c.s.st.mu.Unlock()
	for _, a := range c.s.st.S.Agents {
		if !a.LastSeen.IsZero() {
			return false, "没有 Agent 连到这台面板，无法确认是主面板故障还是本机网络故障"
		}
	}
	return true, "" // no agents yet, so nothing can run twice
}

// ---------- role changes (op held) ----------

func (c *cluster) promote(failover bool) {
	c.mu.Lock()
	old := c.leader
	for _, n := range c.nodes {
		c.term = max(c.term, n.Term)
	}
	c.term++
	c.active, c.synced, c.leader, c.waiting = true, true, "", ""
	now := time.Now()
	for _, n := range c.nodes {
		n.seen, n.alerted = now, false
	}
	c.saveLocked()
	c.mu.Unlock()

	st := c.s.st
	st.mu.Lock()
	for _, a := range st.S.Agents {
		if !a.LastSeen.IsZero() && !a.Alerted {
			a.LastSeen = now // they need a moment to find us; don't report them as offline
		}
	}
	st.normalize()
	st.Save()
	st.mu.Unlock()
	dropStorage()
	log.Printf("cluster: 本机成为主面板（第 %d 任）", c.term)
	if failover {
		go c.s.notify(fmt.Sprintf("🔁 主面板 %s 失联，已自动切换到 %s", old, c.url), false)
	}
}

// stepDownLocked turns the active panel into a standby (mu held).
func (c *cluster) stepDownLocked(leader *nodePing, term int64) {
	log.Printf("cluster: 其他面板已接管（第 %d 任），本机转为备用", term)
	c.active, c.term, c.leaderSeen, c.syncedRev = false, term, time.Now(), ""
	if leader != nil {
		c.leader = leader.URL
	}
	c.saveLocked()
	c.backupState()
	go c.s.wakeAll()
}

// backupState keeps what this panel had before another panel's state replaces it.
func (c *cluster) backupState() {
	b, err := os.ReadFile(c.s.st.path)
	if err == nil {
		err = os.WriteFile(filepath.Join(c.s.dataDir, "state-before-sync-"+time.Now().Format("20060102-150405")+".json"), b, 0o600)
	}
	if err != nil && !os.IsNotExist(err) {
		log.Printf("cluster: 备份旧数据失败: %v", err)
	}
}

// handOver makes target the active panel (planned switch, nothing is lost).
func (c *cluster) handOver(target string) error {
	c.op.Lock()
	defer c.op.Unlock()
	c.mu.Lock()
	if !c.active {
		c.mu.Unlock()
		return errors.New("本机不是主面板")
	}
	term := c.term
	c.active, c.leaderSeen = false, time.Now() // stop changing state before the final sync
	c.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	var p nodePing
	err := c.call(ctx, "POST", fmt.Sprintf("%s/api/cluster/takeover?term=%d", target, term), &p)
	if err != nil { // the answer may have been lost after the switch happened
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var q nodePing
		if c.call(ctx, "GET", target+"/api/cluster/ping", &q) == nil && q.Active {
			p, err = q, nil
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.active = true
		return err
	}
	c.term, c.leader, c.leaderSeen, c.syncedRev = p.Term, target, time.Now(), ""
	c.saveLocked()
	go c.s.wakeAll()
	log.Printf("cluster: 已切换到 %s", target)
	return nil
}

// ---------- replication ----------

type clusterState struct {
	Rev   string `json:"rev"`
	State State  `json:"state"`
}

func (c *cluster) revLocked() string { return fmt.Sprintf("%s:%d", c.boot, c.s.st.rev) } // st.mu held

func (c *cluster) sync() error {
	c.mu.Lock()
	leader, first := c.leader, !c.synced
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var in clusterState
	err := c.call(ctx, "GET", leader+"/api/cluster/state", &in)
	if err == nil && in.State.Settings.PasswordHash == "" {
		err = errors.New("主面板返回的数据不完整")
	}
	if err != nil {
		log.Printf("cluster: 同步失败: %v", err)
		c.mu.Lock()
		c.syncErr = err.Error()
		c.mu.Unlock()
		return err
	}
	st := c.s.st
	st.mu.Lock()
	if first && len(st.S.Agents) > 0 {
		c.backupState()
	}
	st.S = in.State
	st.normalize()
	st.Save()
	st.mu.Unlock()
	dropStorage()
	c.mu.Lock()
	c.syncedRev, c.lastSync, c.syncErr = in.Rev, time.Now(), ""
	if first {
		c.synced = true
		c.saveLocked()
	}
	c.mu.Unlock()
	c.applyNodes()
	return nil
}

// syncLogs copies run logs, newest first and a few at a time. Unfinished ones are refreshed.
func (c *cluster) syncLogs() {
	c.mu.Lock()
	leader, live := c.leader, time.Since(c.logsAt) > 15*time.Second
	if live {
		c.logsAt = time.Now()
	}
	c.mu.Unlock()
	type item struct {
		id    string
		final bool
	}
	var todo []item
	c.s.st.mu.Lock()
	runs := c.s.st.RunsNewestFirst()
	for _, r := range runs[:min(len(runs), 500)] {
		final := r.Status == "success" || r.Status == "failed"
		// a run that just ended may still get its last lines
		if r.Status != "queued" && !c.logsDone[r.ID] && (live || final) && len(todo) < 20 {
			todo = append(todo, item{r.ID, final && time.Since(r.Finished) > 10*time.Second})
		}
	}
	c.s.st.mu.Unlock()
	for _, it := range todo {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		var text string
		err := c.call(ctx, "GET", leader+"/api/cluster/log/"+url.PathEscape(it.id), &text)
		cancel()
		if err != nil {
			return
		}
		if text != "" {
			if err := os.WriteFile(c.s.st.logPath(it.id), []byte(text), 0o600); err != nil {
				log.Printf("cluster: %v", err)
				return
			}
		}
		if it.final {
			c.logsDone[it.id] = true // only touched here, under op
		}
	}
}

// ---------- endpoints for other panels ----------

func (c *cluster) pingNow() nodePing {
	c.s.st.mu.Lock()
	rev := c.revLocked()
	c.s.st.mu.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	p := nodePing{URL: c.url, Active: c.active, Term: c.term, Rev: rev, Version: proto.Version, Synced: -1, Commit: buildCommit, Stamp: myStamp(), Note: c.s.upd.note()}
	if !c.lastSync.IsZero() {
		p.Synced = int64(time.Since(c.lastSync).Seconds())
	}
	return p
}

// peer wraps the handlers that only other panels may call.
func (s *Server) peer(h func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cluster == nil {
			writeErr(w, 404, "这台面板没有启用集群")
			return
		}
		nonce, err := s.cluster.verify(r)
		if err != nil {
			writeErr(w, 403, err.Error())
			return
		}
		h(w, r, nonce)
	}
}

func (s *Server) handleClusterPing(w http.ResponseWriter, r *http.Request, nonce string) {
	s.cluster.reply(w, nonce, s.cluster.pingNow())
}

func (s *Server) handleClusterState(w http.ResponseWriter, r *http.Request, nonce string) {
	s.st.mu.Lock()
	b, err := json.Marshal(struct {
		Rev   string `json:"rev"`
		State *State `json:"state"`
	}{s.cluster.revLocked(), &s.st.S})
	s.st.mu.Unlock()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.cluster.reply(w, nonce, json.RawMessage(b))
}

func (s *Server) handleClusterLog(w http.ResponseWriter, r *http.Request, nonce string) {
	s.st.mu.Lock()
	known := s.st.Run(r.PathValue("id")) != nil
	s.st.mu.Unlock()
	text := ""
	if known {
		text = s.st.ReadLog(r.PathValue("id"))
	}
	s.cluster.reply(w, nonce, text)
}

func (s *Server) handleClusterTakeover(w http.ResponseWriter, r *http.Request, nonce string) {
	c := s.cluster
	c.op.Lock()
	defer c.op.Unlock()
	c.mu.Lock()
	ok := !c.active && c.leader != "" && strconv.FormatInt(c.term, 10) == r.URL.Query().Get("term")
	c.mu.Unlock()
	if !ok {
		writeErr(w, 409, "这台面板还没有跟上当前的主面板，请稍后再试")
		return
	}
	if err := c.sync(); err != nil {
		writeErr(w, 409, "切换前的最后一次同步失败："+err.Error())
		return
	}
	c.promote(false)
	c.reply(w, nonce, c.pingNow())
}

// ---------- endpoint for agents ----------

func (s *Server) handleAgentNode(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	a := s.st.AgentByToken(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	s.st.mu.Unlock()
	if a == nil || a.Token == "" {
		writeErr(w, 401, "invalid token")
		return
	}
	var p proto.NodeProbe
	if err := readJSON(r, &p); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if s.cluster == nil {
		writeJSON(w, 200, proto.NodeInfo{Active: true})
		return
	}
	c := s.cluster
	c.mu.Lock()
	c.votes[a.ID] = agentVote{at: time.Now(), seesActive: p.SeesActive}
	info := proto.NodeInfo{URL: c.url, Active: c.active, Term: c.term}
	c.mu.Unlock()
	writeJSON(w, 200, info)
}

// ---------- endpoints for the UI ----------

func (s *Server) handleClusterStatus(w http.ResponseWriter, r *http.Request) {
	c := s.cluster
	if c == nil {
		writeJSON(w, 200, map[string]any{"enabled": false})
		return
	}
	type node struct {
		nodePing
		Self   bool   `json:"self"`
		Online bool   `json:"online"`
		Error  string `json:"error,omitempty"`
	}
	self := node{nodePing: c.pingNow(), Self: true, Online: true}
	c.mu.Lock()
	out := []node{self}
	for _, p := range c.peers {
		n := c.nodes[p]
		if n == nil {
			out = append(out, node{nodePing: nodePing{URL: p, Synced: -1}, Error: "正在连接"})
			continue
		}
		out = append(out, node{nodePing: n.nodePing, Online: n.err == "", Error: n.err})
	}
	c.mu.Unlock()
	writeJSON(w, 200, map[string]any{"enabled": true, "nodes": out, "fail_after": int(c.failAfter.Seconds())})
}

func (s *Server) handleClusterHandover(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if s.cluster == nil || req.URL == s.cluster.url || !slices.Contains(s.cluster.urls(), req.URL) {
		writeErr(w, 400, "集群里没有这台面板")
		return
	}
	if err := s.cluster.handOver(req.URL); err != nil {
		writeErr(w, 409, "切换失败："+err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

var nodeURL = regexp.MustCompile(`^https?://[\w.\-\[\]:]+$`)

// handleAddNode puts a panel on the list and returns what its install command needs. Adding one
// that is already there only returns that.
func (s *Server) handleAddNode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	c := s.cluster
	if c == nil {
		writeErr(w, 400, "没有启用集群")
		return
	}
	u := normURL(req.URL)
	if p, err := url.Parse(u); err != nil || p.Hostname() == "" || !nodeURL.MatchString(u) {
		writeErr(w, 400, "请填写完整地址，例如 https://backup3.example.com，后面不要带路径")
		return
	}
	if u == c.url {
		writeErr(w, 400, "这是当前主面板的地址")
		return
	}
	// A panel that doesn't know the list yet would lose it when it takes over.
	c.mu.Lock()
	old := ""
	for _, n := range c.nodes {
		if n.Version != "" && n.Version != proto.Version {
			old = n.URL
		}
	}
	c.mu.Unlock()
	if old != "" {
		writeErr(w, 409, "请先把 "+old+" 更新到和主面板相同的版本，再添加新的面板")
		return
	}
	err := c.setNodes(func(nodes []string) []string {
		if !slices.Contains(nodes, u) {
			nodes = append(nodes, u)
		}
		return nodes
	})
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	peers := slices.DeleteFunc(c.urls(), func(p string) bool { return p == u })
	writeJSON(w, 200, map[string]any{"url": u, "peers": peers, "secret": c.secret})
}

func (s *Server) handleRemoveNode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	c := s.cluster
	if c == nil || !slices.Contains(c.urls(), req.URL) {
		writeErr(w, 400, "集群里没有这台面板")
		return
	}
	if req.URL == c.url {
		writeErr(w, 400, "不能移除主面板，请先切换到另一台")
		return
	}
	err := c.setNodes(func(nodes []string) []string {
		return slices.DeleteFunc(nodes, func(p string) bool { return p == req.URL })
	})
	if err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// handlePromote is the manual takeover on a standby whose active panel is gone. There is nobody to
// ask for a session at that point, so it takes the password directly.
func (s *Server) handlePromote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	c := s.cluster
	if c == nil {
		writeErr(w, 400, "没有启用集群")
		return
	}
	if !s.checkLogin(w, r, req.Password) {
		return
	}
	c.op.Lock()
	defer c.op.Unlock()
	best := c.pingAll()
	c.mu.Lock()
	active, synced, member := c.active, c.synced, c.member
	c.mu.Unlock()
	switch {
	case active:
	case best != nil:
		writeErr(w, 409, "主面板已恢复，不需要接管")
		return
	case !synced:
		writeErr(w, 409, "这台面板还没有同步过数据，不能接管")
		return
	case !member:
		writeErr(w, 409, errNotMember)
		return
	default:
		c.promote(false)
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- request routing ----------

// localPath lists what a standby answers itself. Everything else belongs to the active panel.
func localPath(p string) bool {
	switch p {
	case "/api/agent/node", "/api/cluster/ping", "/api/cluster/state", "/api/cluster/takeover", "/api/cluster/promote":
		return true
	}
	if strings.HasPrefix(p, "/api/cluster/log/") {
		return true
	}
	return !strings.HasPrefix(p, "/api/") && !(strings.HasPrefix(p, "/s/") && (strings.HasSuffix(p, "/download") || strings.HasSuffix(p, "/start") || strings.HasSuffix(p, "/file")))
}

func (s *Server) clusterMW(h http.Handler) http.Handler {
	c := s.cluster
	if c == nil {
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forwarded := false
		if ip := r.Header.Get(clusterClientHeader); ip != "" {
			if _, err := c.verify(r); err != nil {
				writeErr(w, 403, err.Error())
				return
			}
			forwarded = true
			r.RemoteAddr = net.JoinHostPort(ip, "0")
			r.Header.Del("X-Forwarded-For")
			if host := r.Header.Get("X-Forwarded-Host"); host != "" {
				r.Host = host
			}
		}
		if localPath(r.URL.Path) || s.active() {
			h.ServeHTTP(w, r)
			return
		}
		c.mu.Lock()
		up := c.leader != "" && time.Since(c.leaderSeen) < c.interval*2+5*time.Second
		c.mu.Unlock()
		if forwarded || !up {
			c.unavailable(w)
			return
		}
		c.proxy.ServeHTTP(w, r)
	})
}

func (c *cluster) unavailable(w http.ResponseWriter) {
	c.mu.Lock()
	wait := max(0, int((c.takeoverDelayLocked() - time.Since(c.leaderSeen)).Seconds()))
	info := map[string]any{"node": c.url, "wait": wait, "blocked": c.waiting, "synced": c.synced}
	c.mu.Unlock()
	writeJSON(w, 503, map[string]any{"error": "主面板暂时无法连接", "standby": info})
}

func (c *cluster) newProxy() *httputil.ReverseProxy {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DialContext = (&net.Dialer{Timeout: 4 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	return &httputil.ReverseProxy{
		Transport:     tr,
		FlushInterval: -1, // AI replies are streamed
		Rewrite: func(p *httputil.ProxyRequest) {
			c.mu.Lock()
			leader := c.leader
			c.mu.Unlock()
			u, err := url.Parse(leader)
			if err != nil {
				return
			}
			p.SetURL(u)
			client := clientIP(p.In)
			p.Out.Header.Set(clusterClientHeader, client)
			p.Out.Header.Set("X-Forwarded-Host", p.In.Host)
			if p.In.TLS != nil {
				p.Out.Header.Set("X-Forwarded-Proto", "https")
			} else if v := p.In.Header.Get("X-Forwarded-Proto"); v != "" {
				p.Out.Header.Set("X-Forwarded-Proto", v)
			}
			c.sign(p.Out, client)
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if r.Context().Err() == nil {
				log.Printf("cluster: 转发到主面板失败: %v", err)
			}
			c.unavailable(w)
		},
		ErrorLog: log.New(&bytes.Buffer{}, "", 0),
	}
}
