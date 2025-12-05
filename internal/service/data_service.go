// Package service 服务层实现
package service

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/privcalc/sandbox-node/internal/domain/sandbox"
	"github.com/privcalc/sandbox-node/internal/domain/task"
	"github.com/privcalc/sandbox-node/internal/storage"
	"github.com/privcalc/sandbox-node/pkg/config"
	perr "github.com/privcalc/sandbox-node/pkg/errors"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"go.uber.org/zap"
)

// dataService 数据服务实现
type dataService struct {
	config  *config.Config
	storage storage.Storage
}

// NewDataService 创建数据服务
func NewDataService(cfg *config.Config, store storage.Storage) DataService {
	return &dataService{
		config:  cfg,
		storage: store,
	}
}

// PrepareData 准备数据（下载并解密）
func (s *dataService) PrepareData(ctx context.Context, t *task.Task) error {
	logger.Info("Preparing data for task",
		zap.String("task_id", string(t.ID)),
		zap.String("sandbox_id", string(t.SandboxID)),
	)

	// 1. 检查 STS Token
	if t.Data.STSToken == nil {
		return perr.InvalidArgument("STS token is required")
	}
	if t.Data.STSToken.IsExpired() {
		return perr.InvalidArgument("STS token has expired")
	}

	// 2. 从 MinIO 下载加密数据
	reader, err := s.storage.Download(ctx, s.config.Storage.DataBucket, t.Data.DataPath)
	if err != nil {
		return perr.Wrap(err, perr.CodeDataNotFound, "failed to download data")
	}
	defer reader.Close()

	// 3. 读取加密数据
	encryptedData, err := io.ReadAll(reader)
	if err != nil {
		return perr.Wrap(err, perr.CodeInternal, "failed to read encrypted data")
	}

	// 4. 验证校验和
	actualChecksum := s.calculateChecksum(encryptedData)
	if t.Data.Checksum != "" && actualChecksum != t.Data.Checksum {
		return perr.InvalidArgumentf("checksum mismatch: expected %s, got %s", t.Data.Checksum, actualChecksum)
	}

	// 5. 获取沙箱私钥并解密 AES 密钥
	privateKey, err := s.loadSandboxPrivateKey(string(t.SandboxID))
	if err != nil {
		return perr.Wrap(err, perr.CodeCertNotFound, "failed to load private key")
	}

	aesKey, err := s.decryptAESKey(t.Data.EncryptedAESKey, privateKey)
	if err != nil {
		return perr.Wrap(err, perr.CodeDataDecryptFailed, "failed to decrypt AES key")
	}

	// 6. 使用 AES 密钥解密数据
	plainData, err := s.decryptData(encryptedData, aesKey)
	if err != nil {
		return perr.Wrap(err, perr.CodeDataDecryptFailed, "failed to decrypt data")
	}

	// 7. 写入到沙箱数据目录
	dataDir := s.getDataDir(string(t.SandboxID))
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return perr.Wrap(err, perr.CodeInternal, "failed to create data dir")
	}

	dataFile := filepath.Join(dataDir, "data.csv")
	if err := os.WriteFile(dataFile, plainData, 0600); err != nil {
		return perr.Wrap(err, perr.CodeInternal, "failed to write data file")
	}

	// 8. 安全擦除 AES 密钥
	s.secureErase(aesKey)

	logger.Info("Data prepared successfully",
		zap.String("task_id", string(t.ID)),
		zap.Int("data_size", len(plainData)),
	)

	return nil
}

// UploadResult 上传结果
func (s *dataService) UploadResult(ctx context.Context, t *task.Task) error {
	logger.Info("Uploading result for task",
		zap.String("task_id", string(t.ID)),
		zap.String("sandbox_id", string(t.SandboxID)),
	)

	// 1. 读取结果文件
	outputDir := s.getOutputDir(string(t.SandboxID))
	resultFiles, err := s.listResultFiles(outputDir)
	if err != nil {
		return perr.Wrap(err, perr.CodeInternal, "failed to list result files")
	}

	if len(resultFiles) == 0 {
		logger.Warn("No result files found")
		return nil
	}

	// 2. 获取沙箱私钥
	privateKey, err := s.loadSandboxPrivateKey(string(t.SandboxID))
	if err != nil {
		return perr.Wrap(err, perr.CodeCertNotFound, "failed to load private key")
	}

	// 3. 解密发送方 AES 密钥
	senderKey, err := s.decryptAESKey(t.Result.EncryptedSenderKey, privateKey)
	if err != nil {
		return perr.Wrap(err, perr.CodeDataDecryptFailed, "failed to decrypt sender key")
	}

	// 4. 处理每个结果文件
	var manifest task.ResultManifest
	manifest.Files = make([]task.ResultFile, 0)

	for _, filePath := range resultFiles {
		// 读取文件
		plainData, err := os.ReadFile(filePath)
		if err != nil {
			return perr.Wrap(err, perr.CodeInternal, "failed to read result file")
		}

		// 加密
		encryptedData, err := s.encryptData(plainData, senderKey)
		if err != nil {
			return perr.Wrap(err, perr.CodeDataEncryptFailed, "failed to encrypt result")
		}

		// 上传
		fileName := filepath.Base(filePath)
		uploadPath := fmt.Sprintf("%s/%s.enc", t.Result.ResultPath, fileName)

		if err := s.storage.Upload(ctx, s.config.Storage.ResultBucket, uploadPath,
			newBytesReader(encryptedData), int64(len(encryptedData))); err != nil {
			return perr.Wrap(err, perr.CodeInternal, "failed to upload result")
		}

		// 记录到清单
		manifest.Files = append(manifest.Files, task.ResultFile{
			Name:     fileName,
			Size:     int64(len(encryptedData)),
			Checksum: s.calculateChecksum(encryptedData),
			Path:     uploadPath,
		})
	}

	// 5. 安全擦除发送方密钥
	s.secureErase(senderKey)

	logger.Info("Result uploaded successfully",
		zap.String("task_id", string(t.ID)),
		zap.Int("file_count", len(manifest.Files)),
	)

	return nil
}

// CleanupData 清理数据（安全擦除）
func (s *dataService) CleanupData(ctx context.Context, sandboxID sandbox.ID) error {
	logger.Info("Cleaning up data", zap.String("sandbox_id", string(sandboxID)))

	// 数据目录
	dataDir := s.getDataDir(string(sandboxID))
	if err := s.secureDelete(dataDir); err != nil {
		logger.Warn("Failed to secure delete data dir", zap.Error(err))
	}

	// 输出目录
	outputDir := s.getOutputDir(string(sandboxID))
	if err := s.secureDelete(outputDir); err != nil {
		logger.Warn("Failed to secure delete output dir", zap.Error(err))
	}

	return nil
}

// loadSandboxPrivateKey 加载沙箱私钥
func (s *dataService) loadSandboxPrivateKey(sandboxID string) (*rsa.PrivateKey, error) {
	keyPath := filepath.Join(s.config.Runtime.SandboxRoot, sandboxID, "certs", "sandbox_key.pem")

	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, perr.Wrap(err, perr.CodeCertNotFound, "failed to read key file")
	}

	block, _ := pem.Decode(keyPEM)
	if block == nil {
		return nil, perr.InvalidArgument("failed to decode PEM block")
	}

	key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return nil, perr.Wrap(err, perr.CodeCertInvalid, "failed to parse private key")
	}

	return key, nil
}

// decryptAESKey 使用 RSA 私钥解密 AES 密钥
func (s *dataService) decryptAESKey(encryptedKey string, privateKey *rsa.PrivateKey) ([]byte, error) {
	// 解码 hex
	ciphertext, err := hex.DecodeString(encryptedKey)
	if err != nil {
		return nil, perr.InvalidArgument("failed to decode encrypted key")
	}

	// RSA-OAEP 解密
	aesKey, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, privateKey, ciphertext, nil)
	if err != nil {
		return nil, perr.Wrap(err, perr.CodeDataDecryptFailed, "failed to decrypt")
	}

	return aesKey, nil
}

// decryptData 使用 AES-GCM 解密数据
func (s *dataService) decryptData(ciphertext, key []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, perr.InvalidArgument("ciphertext too short")
	}

	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]
	return gcm.Open(nil, nonce, ciphertext, nil)
}

// encryptData 使用 AES-GCM 加密数据
func (s *dataService) encryptData(plaintext, key []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

// calculateChecksum 计算 SHA256 校验和
func (s *dataService) calculateChecksum(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

// secureErase 安全擦除内存中的敏感数据
func (s *dataService) secureErase(data []byte) {
	for i := range data {
		data[i] = 0
	}
}

// secureDelete 安全删除文件/目录
func (s *dataService) secureDelete(path string) error {
	// 检查路径是否存在
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}

	if info.IsDir() {
		// 递归删除目录中的所有文件
		entries, err := os.ReadDir(path)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := s.secureDelete(filepath.Join(path, entry.Name())); err != nil {
				return err
			}
		}
		return os.Remove(path)
	}

	// 覆写文件内容
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}

	size := info.Size()
	zeros := make([]byte, 4096)
	for written := int64(0); written < size; {
		n := size - written
		if n > int64(len(zeros)) {
			n = int64(len(zeros))
		}
		if _, err := file.Write(zeros[:n]); err != nil {
			file.Close()
			return err
		}
		written += n
	}
	file.Sync()
	file.Close()

	return os.Remove(path)
}

// getDataDir 获取数据目录
func (s *dataService) getDataDir(sandboxID string) string {
	return filepath.Join(s.config.Runtime.SandboxRoot, sandboxID, "data")
}

// getOutputDir 获取输出目录
func (s *dataService) getOutputDir(sandboxID string) string {
	return filepath.Join(s.config.Runtime.SandboxRoot, sandboxID, "output")
}

// listResultFiles 列出结果文件
func (s *dataService) listResultFiles(dir string) ([]string, error) {
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil, nil
	}

	var files []string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			files = append(files, path)
		}
		return nil
	})

	return files, err
}

// bytesReader 实现 io.Reader
type bytesReader struct {
	data []byte
	pos  int
}

func newBytesReader(data []byte) *bytesReader {
	return &bytesReader{data: data}
}

func (r *bytesReader) Read(p []byte) (n int, err error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	n = copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}
