package utils

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

// CalculateSHA256 计算数据的SHA256哈希
func CalculateSHA256(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

// CalculateSHA256String 计算字符串的SHA256哈希
func CalculateSHA256String(s string) string {
	return CalculateSHA256([]byte(s))
}

// CalculateFileSHA256 计算文件的SHA256哈希
func CalculateFileSHA256(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", fmt.Errorf("failed to calculate hash: %w", err)
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}

// VerifyChecksum 验证校验和
func VerifyChecksum(data []byte, expected string) bool {
	actual := CalculateSHA256(data)
	return actual == expected
}

// VerifyFileChecksum 验证文件校验和
func VerifyFileChecksum(filePath, expected string) (bool, error) {
	actual, err := CalculateFileSHA256(filePath)
	if err != nil {
		return false, err
	}
	return actual == expected, nil
}

