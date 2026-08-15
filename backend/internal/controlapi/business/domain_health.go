package business

import (
	"context"
	"crypto/tls"
	"fmt"
	"github.com/gin-gonic/gin"
	"net"
	"time"
)

func (h *Handler) healthDomain(c *gin.Context) {
	id, yes := pathID(c)
	if !yes {
		return
	}
	var host string
	var port int
	var useTLS bool
	if h.db.QueryRow(c, `SELECT hostname,port,tls_enabled FROM fx_domain_endpoints WHERE id=$1`, id).Scan(&host, &port, &useTLS) != nil {
		c.JSON(404, gin.H{"code": "NOT_FOUND"})
		return
	}
	ctx, cancel := context.WithTimeout(c, 5*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		h.setDomainHealth(c, id, "unhealthy", nil)
		c.JSON(200, gin.H{"code": "OK", "data": gin.H{"status": "unhealthy", "reason": "dns"}})
		return
	}
	var chosen net.IP
	for _, ip := range ips {
		if !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsUnspecified() {
			chosen = ip
			break
		}
	}
	if chosen == nil {
		h.setDomainHealth(c, id, "unhealthy", nil)
		c.JSON(200, gin.H{"code": "OK", "data": gin.H{"status": "unhealthy", "reason": "non_public_dns"}})
		return
	}
	dialer := net.Dialer{Timeout: 4 * time.Second}
	addr := net.JoinHostPort(chosen.String(), fmt.Sprint(port))
	var expires *time.Time
	if useTLS {
		conn, e := tls.DialWithDialer(&dialer, "tcp", addr, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
		err = e
		if e == nil {
			state := conn.ConnectionState()
			if len(state.PeerCertificates) > 0 {
				x := state.PeerCertificates[0].NotAfter
				expires = &x
			}
			_ = conn.Close()
		}
	} else {
		var conn net.Conn
		conn, err = dialer.DialContext(ctx, "tcp", addr)
		if err == nil {
			_ = conn.Close()
		}
	}
	status := "active"
	reason := ""
	if err != nil {
		status = "unhealthy"
		reason = "connect_or_tls"
	}
	h.setDomainHealth(c, id, status, expires)
	h.log(c, "domain.health_check", "domain_endpoint", id)
	c.JSON(200, gin.H{"code": "OK", "data": gin.H{"status": status, "certificate_expires_at": expires, "reason": reason, "resolved_ip": chosen.String()}})
}
func (h *Handler) setDomainHealth(ctx context.Context, id any, status string, expires *time.Time) {
	_, _ = h.db.Exec(ctx, `UPDATE fx_domain_endpoints SET status=$2,certificate_expires_at=$3,last_checked_at=now(),updated_at=now()WHERE id=$1`, id, status, expires)
}
