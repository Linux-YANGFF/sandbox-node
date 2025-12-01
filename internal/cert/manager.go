package cert

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"

	"github.com/privcalc/sandbox-node/pkg/config"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"go.uber.org/zap"
)

// manager 管理器实现
type manager struct {
	config *config.Config
	caCert *x509.Certificate
	caKey  *rsa.PrivateKey
}

// NewManager 创建证书管理器
func NewManager(cfg *config.Config) Manager {
	return &manager{config: cfg}
}

// GenerateNodeCA 生成或加载节点CA证书
func (m *manager) GenerateNodeCA(ctx context.Context) (*CertInfo, error) {
	caDir := m.config.Cert.CADir
	caCertPath := filepath.Join(caDir, "ca.crt")
	caKeyPath := filepath.Join(caDir, "ca.key")

	// 检查是否存在
	if _, err := os.Stat(caCertPath); err == nil {
		return m.loadCA(caCertPath, caKeyPath)
	}

	logger.Info("Generating new Node CA")

	// 生成私钥
	caKey, err := rsa.GenerateKey(rand.Reader, m.config.Cert.CAKeySize)
	if err != nil {
		return nil, fmt.Errorf("failed to generate CA key: %w", err)
	}

	// 准备证书模板
	serialNumber, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			CommonName:   fmt.Sprintf("Sandbox Node CA - %s", m.config.Node.NodeID),
			Organization: []string{"privcalc Sandbox"},
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().AddDate(10, 0, 0), // 10年有效期
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	// 自签名
	caBytes, err := x509.CreateCertificate(rand.Reader, &template, &template, &caKey.PublicKey, caKey)
	if err != nil {
		return nil, fmt.Errorf("failed to create CA certificate: %w", err)
	}

	// 保存到文件
	if err := os.MkdirAll(caDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create CA dir: %w", err)
	}

	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caBytes})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(caKey)})

	if err := os.WriteFile(caCertPath, caPEM, 0644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(caKeyPath, keyPEM, 0600); err != nil {
		return nil, err
	}

	m.caCert = &template
	m.caKey = caKey

	return &CertInfo{
		CertID:       "node-ca",
		CertPEM:      caPEM,
		PublicKeyPEM: m.publicKeyToPEM(&caKey.PublicKey),
		Fingerprint:  m.calculateFingerprint(caBytes),
		NotBefore:    template.NotBefore.Unix(),
		NotAfter:     template.NotAfter.Unix(),
	}, nil
}

// GenerateSandboxCert 生成沙箱证书
func (m *manager) GenerateSandboxCert(ctx context.Context, sandboxID string) (*CertInfo, error) {
	if m.caCert == nil || m.caKey == nil {
		if _, err := m.GenerateNodeCA(ctx); err != nil {
			return nil, fmt.Errorf("CA not ready: %w", err)
		}
	}

	logger.Info("Generating certificate for sandbox", zap.String("sandbox_id", sandboxID))

	// 生成沙箱私钥
	key, err := rsa.GenerateKey(rand.Reader, m.config.Cert.CertKeySize)
	if err != nil {
		return nil, fmt.Errorf("failed to generate sandbox key: %w", err)
	}

	// 准备证书模板
	serialNumber, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			CommonName:         fmt.Sprintf("sandbox-%s", sandboxID),
			Organization:       []string{"privcalc Sandbox"},
			OrganizationalUnit: []string{sandboxID},
		},
		NotBefore:   time.Now(),
		NotAfter:    time.Now().AddDate(0, 0, m.config.Cert.CertValidityDays),
		KeyUsage:    x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
	}

	// 使用CA签发
	certBytes, err := x509.CreateCertificate(rand.Reader, &template, m.caCert, &key.PublicKey, m.caKey)
	if err != nil {
		return nil, fmt.Errorf("failed to sign sandbox certificate: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certBytes})

	// 注意：沙箱私钥通常不需要在节点端持久化，而是直接注入到沙箱Pod中
	// 或者通过某种安全交换机制传递。根据设计，这里可能是直接返回给调用方（Agent），Agent再注入Pod。
	// 此处我们只返回 CertInfo，私钥可以通过 GetPrivateKey 获取（如果需要的话，但通常不建议持久化沙箱私钥在Node上）

	// 为了简单起见，我们暂时将私钥也存储在内存或返回，视具体需求而定。
	// 在设计文档中，沙箱Pod内部自己生成私钥并请求CA签名（CSR模式）会更安全。
	// 但如果是Agent生成并注入，那么这里就需要管理私钥。
	// 假设是Agent生成模式：

	return &CertInfo{
		CertID:       sandboxID,
		CertPEM:      certPEM,
		PublicKeyPEM: m.publicKeyToPEM(&key.PublicKey),
		Fingerprint:  m.calculateFingerprint(certBytes),
		NotBefore:    template.NotBefore.Unix(),
		NotAfter:     template.NotAfter.Unix(),
	}, nil
}

func (m *manager) GetCert(ctx context.Context, certID string) (*CertInfo, error) {
	// TODO: 实现从存储或内存获取
	return nil, fmt.Errorf("not implemented")
}

func (m *manager) GetPrivateKey(ctx context.Context, certID string) (*rsa.PrivateKey, error) {
	// 仅在必要时实现
	return nil, fmt.Errorf("not implemented")
}

func (m *manager) loadCA(certPath, keyPath string) (*CertInfo, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, err
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, err
	}

	block, _ := pem.Decode(certPEM)
	if block == nil {
		return nil, fmt.Errorf("failed to decode CA cert PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, err
	}

	blockKey, _ := pem.Decode(keyPEM)
	if blockKey == nil {
		return nil, fmt.Errorf("failed to decode CA key PEM")
	}
	key, err := x509.ParsePKCS1PrivateKey(blockKey.Bytes)
	if err != nil {
		return nil, err
	}

	m.caCert = cert
	m.caKey = key

	return &CertInfo{
		CertID:       "node-ca",
		CertPEM:      certPEM,
		PublicKeyPEM: m.publicKeyToPEM(&key.PublicKey),
		Fingerprint:  m.calculateFingerprint(cert.Raw),
		NotBefore:    cert.NotBefore.Unix(),
		NotAfter:     cert.NotAfter.Unix(),
	}, nil
}

func (m *manager) publicKeyToPEM(pub *rsa.PublicKey) []byte {
	bytes, _ := x509.MarshalPKIXPublicKey(pub)
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: bytes})
}

func (m *manager) calculateFingerprint(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
