package grpc

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"os"
	"time"

	"github.com/privcalc/sandbox-node/internal/infrastructure/grpc/types"
	"github.com/privcalc/sandbox-node/internal/service"
	"github.com/privcalc/sandbox-node/pkg/config"
	perr "github.com/privcalc/sandbox-node/pkg/errors"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

// Client gRPC客户端封装
type Client struct {
	config *config.Config
	conn   *grpc.ClientConn
	// node   pb.NodeServiceClient

	stopCh  chan struct{}
	running bool
}

// NewClient 创建客户端
func NewClient(cfg *config.Config) (*Client, error) {
	return &Client{config: cfg, stopCh: make(chan struct{})}, nil
}

// Start 连接到中心节点
func (c *Client) Start(ctx context.Context) error {
	addr := c.config.Center.Endpoint
	logger.Info("Connecting to center", zap.String("addr", addr))

	var opts []grpc.DialOption

	// 配置 TLS
	if c.config.Center.TLS.Enabled {
		creds, err := c.loadTLSCredentials()
		if err != nil {
			return perr.Wrap(err, perr.CodeGRPCConnectionFailed, "load TLS credentials failed")
		}
		opts = append(opts, grpc.WithTransportCredentials(creds))
	} else {
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	}

	// 连接超时
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	conn, err := grpc.DialContext(ctx, addr, opts...)
	if err != nil {
		return perr.Wrap(err, perr.CodeGRPCConnectionFailed, "failed to dial center")
	}

	c.conn = conn
	// c.node = pb.NewNodeServiceClient(conn)

	// auto register
	_, regErr := c.RegisterNodeTyped(ctx, &types.RegisterNodeRequest{NodeId: c.config.Node.NodeID})
	if regErr != nil {
		logger.Warn("Register node failed", zap.Error(regErr))
	}

	// start heartbeat loop
	c.running = true
	go c.heartbeatLoop()

	return nil
}

// Stop 关闭连接
func (c *Client) Stop(ctx context.Context) error {
	if c.conn != nil {
		close(c.stopCh)
		c.running = false
		return c.conn.Close()
	}
	return nil
}

// RegisterNodeTyped 注册节点（强类型）
func (c *Client) RegisterNodeTyped(ctx context.Context, req *types.RegisterNodeRequest) (*types.RegisterNodeResponse, error) {
	// if c.node == nil { return nil, perr.Unavailable("grpc client not ready") }
	// return c.node.RegisterNode(ctx, req)
	return &types.RegisterNodeResponse{Status: "OK"}, nil
}

// HeartbeatTyped 发送心跳（强类型）
func (c *Client) HeartbeatTyped(ctx context.Context, req *types.HeartbeatRequest) (*types.HeartbeatResponse, error) {
	// if c.node == nil { return nil, perr.Unavailable("grpc client not ready") }
	// return c.node.Heartbeat(ctx, req)
	return &types.HeartbeatResponse{Alive: true}, nil
}

// 实现 RegistryService 接口
var _ service.RegistryService = (*Client)(nil)

// Note: Module lifecycle is managed by Application; RegistryService focuses on RPC methods

func (c *Client) loadTLSCredentials() (credentials.TransportCredentials, error) {
	// 加载 CA
	caCert, err := os.ReadFile(c.config.Center.TLS.CAFile)
	if err != nil {
		return nil, perr.Wrap(err, perr.CodeInternal, "failed to read CA cert")
	}

	certPool := x509.NewCertPool()
	if !certPool.AppendCertsFromPEM(caCert) {
		return nil, perr.InvalidArgument("failed to append CA cert")
	}

	// 加载客户端证书
	clientCert, err := tls.LoadX509KeyPair(c.config.Center.TLS.CertFile, c.config.Center.TLS.KeyFile)
	if err != nil {
		return nil, perr.Wrap(err, perr.CodeInternal, "failed to load client cert/key")
	}

	config := &tls.Config{
		Certificates: []tls.Certificate{clientCert},
		RootCAs:      certPool,
	}

	return credentials.NewTLS(config), nil
}

// 实现 RegistryService 泛型签名
func (c *Client) RegisterNode(ctx context.Context, req interface{}) (interface{}, error) {
	r, ok := req.(*types.RegisterNodeRequest)
	if !ok {
		return nil, perr.InvalidArgument("invalid RegisterNode request type")
	}
	return c.RegisterNodeTyped(ctx, r)
}

func (c *Client) Heartbeat(ctx context.Context, req interface{}) (interface{}, error) {
	r, ok := req.(*types.HeartbeatRequest)
	if !ok {
		return nil, perr.InvalidArgument("invalid Heartbeat request type")
	}
	return c.HeartbeatTyped(ctx, r)
}

// Module-compatible helpers (implicit interface)
func (c *Client) Name() string { return "grpc-registry-client" }
func (c *Client) Ready(ctx context.Context) error {
	if c.conn == nil {
		return perr.Unavailable("grpc connection not established")
	}
	return nil
}

func (c *Client) heartbeatLoop() {
	ticker := time.NewTicker(c.config.Heartbeat.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-c.stopCh:
			return
		case <-ticker.C:
			_, err := c.HeartbeatTyped(context.Background(), &types.HeartbeatRequest{NodeId: c.config.Node.NodeID})
			if err != nil {
				logger.Warn("Heartbeat failed", zap.Error(err))
			}
		}
	}
}
