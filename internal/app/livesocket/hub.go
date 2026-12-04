// Package livesocket serves the dashboard's live socket from the backend itself
// for instances that cannot run the separate realtime service. It speaks the
// Phoenix V1 JSON protocol the dashboard already uses and forwards a narrow,
// non-sensitive set of events: the audit spine on the org topic and the user's
// own account events on the user topic. Presence and entity topics are refused.
package livesocket

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
	"github.com/warmbly/warmbly/internal/models"
)

const (
	maxPerUser     = 10
	maxConnections = 2000
	maxTopics      = 8
	sendBuffer     = 64
	readLimit      = 64 << 10
	readTimeout    = 75 * time.Second
	writeTimeout   = 10 * time.Second
	recheckEvery   = 2 * time.Minute
)

// SessionLive reports whether the session a ticket was minted from can still authenticate.
type SessionLive func(ctx context.Context, sessionID uuid.UUID) (bool, error)

// MemberLookup returns the caller's membership in an organization, or nil when there is none.
type MemberLookup func(ctx context.Context, orgID, userID uuid.UUID) (*models.OrganizationMember, error)

// Hub fans events from the Redis realtime channel out to the sockets it serves.
type Hub struct {
	rdb     *redis.Client
	channel string
	session SessionLive
	member  MemberLookup

	mu      sync.Mutex
	conns   map[*conn]struct{}
	perUser map[uuid.UUID]int

	upgrader websocket.Upgrader
}

// New builds a hub reading the given Redis channel.
func New(rdb *redis.Client, channel string, session SessionLive, member MemberLookup) *Hub {
	return &Hub{
		rdb:     rdb,
		channel: channel,
		session: session,
		member:  member,
		conns:   map[*conn]struct{}{},
		perUser: map[uuid.UUID]int{},
		upgrader: websocket.Upgrader{
			ReadBufferSize:  4096,
			WriteBufferSize: 4096,
			// The CORS middleware has already refused a browser origin outside the allowlist.
			CheckOrigin: func(*http.Request) bool { return true },
		},
	}
}

// Run subscribes to the event channel until ctx ends.
func (h *Hub) Run(ctx context.Context) {
	sub := h.rdb.Subscribe(ctx, h.channel)
	defer func() { _ = sub.Close() }()
	ch := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			var event map[string]any
			if err := json.Unmarshal([]byte(msg.Payload), &event); err != nil {
				continue
			}
			h.dispatch(event)
		}
	}
}

func (h *Hub) dispatch(event map[string]any) {
	h.mu.Lock()
	targets := make([]*conn, 0, len(h.conns))
	for c := range h.conns {
		targets = append(targets, c)
	}
	h.mu.Unlock()
	for _, c := range targets {
		c.deliver(event)
	}
}

// Serve upgrades the request and runs the socket for an already verified ticket.
func (h *Hub) Serve(w http.ResponseWriter, r *http.Request, userID, sessionID uuid.UUID) {
	live, err := h.session(r.Context(), sessionID)
	if err != nil || !live {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	h.mu.Lock()
	if len(h.conns) >= maxConnections || h.perUser[userID] >= maxPerUser {
		h.mu.Unlock()
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	h.perUser[userID]++
	h.mu.Unlock()

	ws, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.release(userID)
		return
	}
	c := &conn{
		hub:       h,
		ws:        ws,
		userID:    userID,
		sessionID: sessionID,
		send:      make(chan []byte, sendBuffer),
		done:      make(chan struct{}),
		topics:    map[string]*topic{},
	}
	h.mu.Lock()
	h.conns[c] = struct{}{}
	h.mu.Unlock()

	go c.writeLoop()
	go c.recheckLoop()
	c.readLoop()
}

func (h *Hub) release(userID uuid.UUID) {
	h.mu.Lock()
	if h.perUser[userID] <= 1 {
		delete(h.perUser, userID)
	} else {
		h.perUser[userID]--
	}
	h.mu.Unlock()
}

func (h *Hub) remove(c *conn) {
	h.mu.Lock()
	_, ok := h.conns[c]
	delete(h.conns, c)
	h.mu.Unlock()
	if ok {
		h.release(c.userID)
	}
}

type topic struct {
	joinRef    string
	orgID      uuid.UUID
	restricted bool
}

type frame struct {
	Topic   string          `json:"topic"`
	Event   string          `json:"event"`
	Payload json.RawMessage `json:"payload"`
	Ref     *string         `json:"ref"`
	JoinRef *string         `json:"join_ref,omitempty"`
}

type conn struct {
	hub       *Hub
	ws        *websocket.Conn
	userID    uuid.UUID
	sessionID uuid.UUID
	send      chan []byte
	done      chan struct{}
	closeOnce sync.Once

	mu     sync.Mutex
	topics map[string]*topic
}

func (c *conn) close() {
	c.closeOnce.Do(func() {
		close(c.done)
		_ = c.ws.Close()
		c.hub.remove(c)
	})
}

func (c *conn) readLoop() {
	defer c.close()
	c.ws.SetReadLimit(readLimit)
	for {
		_ = c.ws.SetReadDeadline(time.Now().Add(readTimeout))
		_, data, err := c.ws.ReadMessage()
		if err != nil {
			return
		}
		var f frame
		if json.Unmarshal(data, &f) != nil {
			continue
		}
		switch f.Event {
		case "heartbeat":
			c.reply("phoenix", f.Ref, f.JoinRef, "ok", map[string]any{})
		case "phx_join":
			c.join(f)
		case "phx_leave":
			c.mu.Lock()
			delete(c.topics, f.Topic)
			c.mu.Unlock()
			c.reply(f.Topic, f.Ref, f.JoinRef, "ok", map[string]any{})
		}
	}
}

func (c *conn) join(f frame) {
	refuse := func(reason string) {
		c.reply(f.Topic, f.Ref, f.JoinRef, "error", map[string]any{"reason": reason})
	}
	joinRef := ""
	if f.JoinRef != nil {
		joinRef = *f.JoinRef
	} else if f.Ref != nil {
		joinRef = *f.Ref
	}
	c.mu.Lock()
	_, rejoin := c.topics[f.Topic]
	full := len(c.topics) >= maxTopics
	c.mu.Unlock()
	if full && !rejoin {
		refuse("too_many_topics")
		return
	}

	kind, id, _ := strings.Cut(f.Topic, ":")
	t := &topic{joinRef: joinRef}
	switch kind {
	case "user":
		if id != c.userID.String() {
			refuse("unauthorized")
			return
		}
	case "org":
		orgID, err := uuid.Parse(id)
		if err != nil {
			refuse("unauthorized")
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		member, err := c.hub.member(ctx, orgID, c.userID)
		cancel()
		if err != nil || member == nil {
			refuse("unauthorized")
			return
		}
		t.orgID = orgID
		t.restricted = member.AccessScope == models.AccessScopeRestricted
	default:
		refuse("unauthorized")
		return
	}
	c.mu.Lock()
	c.topics[f.Topic] = t
	c.mu.Unlock()
	c.reply(f.Topic, f.Ref, f.JoinRef, "ok", map[string]any{})
}

func (c *conn) reply(topicName string, ref, joinRef *string, status string, response map[string]any) {
	payload, _ := json.Marshal(map[string]any{"status": status, "response": response})
	c.push(frame{Topic: topicName, Event: "phx_reply", Payload: payload, Ref: ref, JoinRef: joinRef})
}

func (c *conn) push(f frame) {
	data, err := json.Marshal(f)
	if err != nil {
		return
	}
	select {
	case c.send <- data:
	case <-c.done:
	default:
		// A socket that cannot keep up is dropped; the dashboard reconnects and refetches.
		go c.close()
	}
}

func (c *conn) writeLoop() {
	defer c.close()
	for {
		select {
		case <-c.done:
			return
		case data := <-c.send:
			_ = c.ws.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := c.ws.WriteMessage(websocket.TextMessage, data); err != nil {
				return
			}
		}
	}
}

// recheckLoop ends the socket once its session or a joined membership is gone.
func (c *conn) recheckLoop() {
	ticker := time.NewTicker(recheckEvery)
	defer ticker.Stop()
	for {
		select {
		case <-c.done:
			return
		case <-ticker.C:
			if !c.stillAllowed() {
				c.close()
				return
			}
		}
	}
}

func (c *conn) stillAllowed() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	live, err := c.hub.session(ctx, c.sessionID)
	if err != nil || !live {
		return false
	}
	c.mu.Lock()
	orgs := map[string]uuid.UUID{}
	for name, t := range c.topics {
		if t.orgID != uuid.Nil {
			orgs[name] = t.orgID
		}
	}
	c.mu.Unlock()
	for name, orgID := range orgs {
		member, err := c.hub.member(ctx, orgID, c.userID)
		if err != nil || member == nil {
			return false
		}
		c.mu.Lock()
		if t, ok := c.topics[name]; ok {
			t.restricted = member.AccessScope == models.AccessScopeRestricted
		}
		c.mu.Unlock()
	}
	return true
}

var personalEvents = map[string]bool{
	"USER_UPDATED":             true,
	"USER_PREFERENCES_UPDATED": true,
	"NOTIFICATION_CREATED":     true,
}

func (c *conn) deliver(event map[string]any) {
	eventType := str(event["event_type"])
	userID := str(event["user_id"])
	orgID := str(event["org_id"])
	if orgID == "" {
		orgID = str(event["organization_id"])
	}
	me := c.userID.String()

	if eventType == "SESSIONS_REVOKED" && userID == me {
		c.close()
		return
	}
	if eventType == "AUDIT_CREATED" && str(event["entity_type"]) == "organization_member" &&
		str(event["action"]) == "remove" && str(event["entity_id"]) == me {
		c.close()
		return
	}

	payload, err := json.Marshal(event)
	if err != nil {
		return
	}
	// The publisher moves an actor's own events to their user topic, naming the org in authorization_org_id.
	authOrg := str(event["authorization_org_id"])
	ownMembership := str(event["entity_type"]) == "organization_member" && str(event["entity_id"]) == me
	c.mu.Lock()
	var out []string
	_, onUser := c.topics["user:"+me]
	if eventType == "AUDIT_CREATED" {
		// A restricted member sees only audit entries about their own membership.
		if t, ok := c.topics["org:"+orgID]; ok && orgID != "" && (!t.restricted || ownMembership) {
			out = append(out, "org:"+orgID)
		}
		if t, ok := c.topics["org:"+authOrg]; ok && orgID == "" && authOrg != "" && userID == me && onUser && (!t.restricted || ownMembership) {
			out = append(out, "user:"+me)
		}
	}
	if personalEvents[eventType] && userID == me && onUser {
		scope := orgID
		if scope == "" {
			scope = authOrg
		}
		if _, joined := c.topics["org:"+scope]; scope == "" || joined {
			out = append(out, "user:"+me)
		}
	}
	c.mu.Unlock()
	for _, name := range out {
		c.push(frame{Topic: name, Event: eventType, Payload: payload})
	}
}

func str(v any) string {
	s, _ := v.(string)
	return s
}
