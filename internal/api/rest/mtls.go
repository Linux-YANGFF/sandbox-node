package rest

import (
	"crypto/tls"
	"crypto/x509"
	"io/ioutil"

	"github.com/gin-gonic/gin"
	perr "github.com/privcalc/sandbox-node/pkg/errors"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"go.uber.org/zap"
)

// MTLSMiddleware mTLS 验证中间件
// 如果网关已经处理了 mTLS，这里可以作为二次校验或获取身份信息
func MTLSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 网关模式：如果前置网关已经做了 mTLS 终止，这里允许无 TLS，但要求透传身份（可根据需要扩展）
		if c.Request.TLS == nil || len(c.Request.TLS.PeerCertificates) == 0 {
			// 示例：从头部读取网关透传的客户端主题（可按需替换）
			subject := c.GetHeader("X-Client-Subject")
			if subject == "" {
				c.Error(perr.Unauthorized("Client certificate required"))
				c.Abort()
				return
			}
			c.Set("client_subject", subject)
			c.Next()
			return
		}

		cert := c.Request.TLS.PeerCertificates[0]
		logger.Debug("API Request authenticated via mTLS",
			zap.String("subject", cert.Subject.CommonName),
			zap.String("issuer", cert.Issuer.CommonName))

		// 将证书信息注入上下文，供后续 Handler 使用
		c.Set("client_cert", cert)
		c.Next()
	}
}

// SetupTLSConfig 配置 mTLS
func (s *Server) setupTLSConfig() (*tls.Config, error) {
	if !s.app.Config().API.REST.TLSEnabled {
		return nil, nil
	}

	// 自签发 CA 校验方案
	caPath := s.app.Config().Cert.CADir + "/ca.pem"
	caPEM, err := ioutil.ReadFile(caPath)
	if err != nil {
		return nil, perr.Wrap(err, perr.CodeCertNotFound, "failed to read CA pem")
	}
	caCertPool := x509.NewCertPool()
	if !caCertPool.AppendCertsFromPEM(caPEM) {
		return nil, perr.InvalidArgument("failed to append CA cert")
	}

	return &tls.Config{
		ClientCAs:  caCertPool,
		ClientAuth: tls.RequireAndVerifyClientCert,
		MinVersion: tls.VersionTLS12,
	}, nil
}
