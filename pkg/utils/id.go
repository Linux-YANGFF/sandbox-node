// Package utils 提供通用工具函数
package utils

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// GenerateUUID 生成UUID
func GenerateUUID() string {
	return uuid.New().String()
}

// GenerateShortID 生成短ID（8位随机字符）
func GenerateShortID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// GenerateSandboxID 生成沙箱ID
func GenerateSandboxID(prefix string) string {
	return fmt.Sprintf("%s-%s", prefix, GenerateShortID())
}

// GenerateWorkspaceID 生成工作空间ID
func GenerateWorkspaceID() string {
	return fmt.Sprintf("ws-%s", GenerateShortID())
}

// GenerateArtifactID 生成工件ID
func GenerateArtifactID() string {
	return fmt.Sprintf("artifact-%s", GenerateShortID())
}

// SanitizeID 清理ID（移除非法字符）
func SanitizeID(id string) string {
	// Kubernetes资源名称只能包含小写字母、数字和短横线
	id = strings.ToLower(id)
	id = strings.ReplaceAll(id, "_", "-")
	return id
}

