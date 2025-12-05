package gateway

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"

	"github.com/privcalc/sandbox-node/pkg/logger"
	"go.uber.org/zap"
)

// middleware 定义中间件类型
type middleware func(http.Handler) http.Handler

// chainMiddleware 组装中间件
func (g *gateway) chainMiddleware(next http.Handler) http.Handler {
	// 中间件执行顺序：mTLS -> Auth -> RateLimit -> Proxy
	// 注意：Wrap 顺序是相反的
	h := next
	h = g.rateLimitMiddleware(h)
	h = g.authMiddleware(h)
	if g.config.Gateway.TLSEnabled {
		h = g.mtlsMiddleware(h)
	}
	return h
}

// mtlsMiddleware mTLS 验证中间件
// 实际上 mTLS 是在 TLS 握手阶段完成的，这里主要是检查连接状态
func (g *gateway) mtlsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
			http.Error(w, "Client certificate required", http.StatusUnauthorized)
			return
		}

		// 获取客户端证书信息
		cert := r.TLS.PeerCertificates[0]
		logger.Debug("Client certificate verified",
			zap.String("subject", cert.Subject.CommonName),
			zap.String("issuer", cert.Issuer.CommonName))

		next.ServeHTTP(w, r)
	})
}

// authMiddleware 鉴权中间件 (Token验证)
func (g *gateway) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// TODO: 实现具体的 Token 验证逻辑
		// token := r.Header.Get("Authorization")
		// if !isValid(token) { ... }
		next.ServeHTTP(w, r)
	})
}

// rateLimitMiddleware 流控中间件
func (g *gateway) rateLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// TODO: 集成 rate limiter 库
		next.ServeHTTP(w, r)
	})
}

// setupTLSConfig 配置 mTLS
func (g *gateway) setupTLSConfig() (*tls.Config, error) {
	// 加载 CA
	caCert, err := g.certManager.GetCert(context.Background(), "node-ca") // 假设 API 支持
	if err != nil {
		return nil, fmt.Errorf("failed to get CA cert: %w", err)
	}

	caCertPool := x509.NewCertPool()
	if !caCertPool.AppendCertsFromPEM(caCert.CertPEM) {
		return nil, fmt.Errorf("failed to append CA cert")
	}

	// 加载服务端证书 (Node Cert)
	// certInfo, err := g.certManager.GetCert(context.Background(), g.config.Node.NodeID)
	// ...

	return &tls.Config{
		ClientCAs:  caCertPool,
		ClientAuth: tls.RequireAndVerifyClientCert,
		// Certificates: []tls.Certificate{serverCert},
	}, nil
}
