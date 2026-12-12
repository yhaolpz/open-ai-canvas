package handler

import (
	"context"
	"crypto/subtle"
	"errors"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"yingce/backend/internal/service"
)

const studioSessionKey = "ahab.studio.session"

// Only the local studio server behind the instance gateway carries the key.
// No owner token or credentials are returned to the browser.
func StudioAccess(svc *service.Service, addr, owner, key string) (gin.HandlerFunc, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || !net.ParseIP(host).IsLoopback() || len(key) < 32 || owner == "" {
		return nil, errors.New("single-user studio requires a loopback listener, owner and private proxy key")
	}
	session, err := svc.StudioSession(owner)
	if err != nil {
		return nil, err
	}
	actor, err := svc.CurrentUser(session.Session)
	if err != nil {
		return nil, err
	}
	if err := svc.SyncStudioWorkflows(context.Background(), actor); err != nil {
		log.Printf("studio workflow discovery: %v", err)
	}
	renew := time.Now().Add(time.Duration(session.MaxAgeSecs)*time.Second - time.Hour)
	var mu sync.Mutex
	sessionFor := func(check bool) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		valid := time.Now().Before(renew)
		if valid && check {
			_, err := svc.CurrentUser(session.Session)
			valid = err == nil
		}
		if !valid {
			next, err := svc.StudioSession(owner)
			if err != nil {
				return "", err
			}
			session = next
			renew = time.Now().Add(time.Duration(next.MaxAgeSecs)*time.Second - time.Hour)
		}
		return session.Session, nil
	}
	return func(c *gin.Context) {
		proof := c.GetHeader("X-Ahab-Studio-Key")
		c.Request.Header.Del("X-Ahab-Studio-Key")
		ip, _, _ := net.SplitHostPort(c.Request.RemoteAddr)
		site := c.GetHeader("Sec-Fetch-Site")
		if !net.ParseIP(ip).IsLoopback() || subtle.ConstantTimeCompare([]byte(proof), []byte(key)) != 1 || (site != "" && site != "same-origin" && site != "none") {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		path := c.Request.URL.Path
		if strings.HasPrefix(path, "/api/auth/") && path != "/api/auth/session" && path != "/api/auth/settings" && !strings.HasPrefix(path, "/api/auth/profile") {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		value, err := sessionFor(path == "/api/auth/session")
		if err != nil {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		c.Set(studioSessionKey, value)
		c.Next()
	}, nil
}
