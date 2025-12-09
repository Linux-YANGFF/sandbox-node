package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/privcalc/sandbox-node/internal/infrastructure/grpc/types"
	perr "github.com/privcalc/sandbox-node/pkg/errors"
	"github.com/privcalc/sandbox-node/pkg/logger"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// CRD 常量
const (
	StorageRegistrationGroup    = "sandbox.privcalc.io"
	StorageRegistrationVersion  = "v1alpha1"
	StorageRegistrationResource = "storageregistrations"
)

// StorageRegistrationSpec 与 RegisterOptions 对齐的 CRD Spec
type StorageRegistrationSpec struct {
	StorageId            string            `json:"storageId"`
	StorageType          string            `json:"storageType"`
	Endpoint             string            `json:"endpoint"`
	Region               string            `json:"region"`
	UseSSL               bool              `json:"useSSL"`
	PathStyle            bool              `json:"pathStyle"`
	Bucket               string            `json:"bucket"`
	Prefix               string            `json:"prefix"`
	TimeoutMs            int64             `json:"timeoutMs"`
	Metadata             map[string]string `json:"metadata"`
	CredentialSecretName string            `json:"credentialSecretName"`
	AccessKeyKey         string            `json:"accessKeyKey"`
	SecretKeyKey         string            `json:"secretKeyKey"`
	SessionTokenKey      string            `json:"sessionTokenKey"`
	TLSSkipVerify        bool              `json:"tlsSkipVerify"`
}

// StorageRegistration CRD 对象（最小字段）
type StorageRegistration struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              StorageRegistrationSpec `json:"spec,omitempty"`
}

// K8sStorageController 监听 CRD 并同步到 Manager
type K8sStorageController struct {
	mgr       *Manager
	namespace string
	dyn       dynamic.Interface
	core      kubernetes.Interface
	stopCh    chan struct{}
	gvr       schema.GroupVersionResource
}

// NewK8sStorageController 创建控制器
func NewK8sStorageController(kubeconfig string, mgr *Manager, namespace string) (*K8sStorageController, error) {
	if mgr == nil {
		return nil, perr.InvalidArgument("storage manager is nil")
	}

	cfg, err := buildRestConfig(kubeconfig)
	if err != nil {
		return nil, err
	}

	dyn, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create dynamic client: %w", err)
	}

	core, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create k8s client: %w", err)
	}

	if namespace == "" {
		namespace = metav1.NamespaceDefault
	}

	return &K8sStorageController{
		mgr:       mgr,
		namespace: namespace,
		dyn:       dyn,
		core:      core,
		stopCh:    make(chan struct{}),
		gvr: schema.GroupVersionResource{
			Group:    StorageRegistrationGroup,
			Version:  StorageRegistrationVersion,
			Resource: StorageRegistrationResource,
		},
	}, nil
}

func buildRestConfig(kubeconfig string) (*rest.Config, error) {
	if kubeconfig != "" {
		return clientcmd.BuildConfigFromFlags("", kubeconfig)
	}
	return rest.InClusterConfig()
}

// Name 模块名（兼容 app.Module）
func (c *K8sStorageController) Name() string { return "k8s-storage-controller" }

// Start 开始监听
func (c *K8sStorageController) Start(ctx context.Context) error {
	if c.dyn == nil || c.core == nil {
		return perr.Unavailable("k8s client not ready")
	}

	// 同步现有
	if err := c.syncExisting(ctx); err != nil {
		logger.Warn("sync existing storage registrations failed", zap.Error(err))
	}

	// 监听变更
	go c.watchLoop()
	return nil
}

// Ready 就绪检查
func (c *K8sStorageController) Ready(ctx context.Context) error {
	return nil
}

// Stop 停止监听
func (c *K8sStorageController) Stop(ctx context.Context) error {
	close(c.stopCh)
	return nil
}

func (c *K8sStorageController) syncExisting(ctx context.Context) error {
	list, err := c.dyn.Resource(c.gvr).Namespace(c.namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}
	for _, item := range list.Items {
		if err := c.applyRegistration(ctx, &item); err != nil {
			logger.Warn("apply storage registration failed", zap.Error(err))
		}
	}
	return nil
}

func (c *K8sStorageController) watchLoop() {
	for {
		select {
		case <-c.stopCh:
			return
		default:
		}

		w, err := c.dyn.Resource(c.gvr).Namespace(c.namespace).Watch(context.Background(), metav1.ListOptions{})
		if err != nil {
			logger.Warn("watch storage registration failed", zap.Error(err))
			time.Sleep(5 * time.Second)
			continue
		}

		for event := range w.ResultChan() {
			obj, ok := event.Object.(*unstructured.Unstructured)
			if !ok {
				continue
			}
			switch event.Type {
			case watch.Added, watch.Modified:
				if err := c.applyRegistration(context.Background(), obj); err != nil {
					logger.Warn("apply storage registration failed", zap.Error(err))
				}
			case watch.Deleted:
				id := obj.GetName()
				c.mgr.Unregister(id)
			}
		}
		time.Sleep(1 * time.Second)
	}
}

func (c *K8sStorageController) applyRegistration(ctx context.Context, obj *unstructured.Unstructured) error {
	spec := parseSpec(obj)
	if spec.StorageId == "" {
		spec.StorageId = obj.GetName()
	}

	var accessKey, secretKey, sessionToken string
	if spec.CredentialSecretName != "" {
		secret, err := c.core.CoreV1().Secrets(c.namespace).Get(ctx, spec.CredentialSecretName, metav1.GetOptions{})
		if err != nil {
			return fmt.Errorf("get secret %s failed: %w", spec.CredentialSecretName, err)
		}
		accessKey = getFromSecret(secret, spec.AccessKeyKey, "accessKey")
		secretKey = getFromSecret(secret, spec.SecretKeyKey, "secretKey")
		sessionToken = getFromSecret(secret, spec.SessionTokenKey, "sessionToken")
	}

	timeout := time.Duration(spec.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 30 * time.Second
	}

	_, err := c.mgr.Register(ctx, RegisterOptions{
		ID:            spec.StorageId,
		Type:          types.StorageType(spec.StorageType),
		Endpoint:      spec.Endpoint,
		Region:        spec.Region,
		UseSSL:        spec.UseSSL,
		PathStyle:     spec.PathStyle,
		Bucket:        spec.Bucket,
		Prefix:        spec.Prefix,
		Timeout:       timeout,
		Metadata:      spec.Metadata,
		AccessKey:     accessKey,
		SecretKey:     secretKey,
		SessionToken:  sessionToken,
		TLSSkipVerify: spec.TLSSkipVerify,
	})
	return err
}

func parseSpec(obj *unstructured.Unstructured) StorageRegistrationSpec {
	specMap, ok := obj.Object["spec"].(map[string]interface{})
	if !ok {
		return StorageRegistrationSpec{}
	}
	spec := StorageRegistrationSpec{
		StorageId:            getString(specMap, "storageId"),
		StorageType:          getString(specMap, "storageType"),
		Endpoint:             getString(specMap, "endpoint"),
		Region:               getString(specMap, "region"),
		UseSSL:               getBool(specMap, "useSSL"),
		PathStyle:            getBool(specMap, "pathStyle"),
		Bucket:               getString(specMap, "bucket"),
		Prefix:               getString(specMap, "prefix"),
		TimeoutMs:            getInt64(specMap, "timeoutMs"),
		Metadata:             getStringMap(specMap, "metadata"),
		CredentialSecretName: getString(specMap, "credentialSecretName"),
		AccessKeyKey:         getString(specMap, "accessKeyKey"),
		SecretKeyKey:         getString(specMap, "secretKeyKey"),
		SessionTokenKey:      getString(specMap, "sessionTokenKey"),
		TLSSkipVerify:        getBool(specMap, "tlsSkipVerify"),
	}
	return spec
}

func getString(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func getBool(m map[string]interface{}, key string) bool {
	if v, ok := m[key]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return false
}

func getInt64(m map[string]interface{}, key string) int64 {
	if v, ok := m[key]; ok {
		switch val := v.(type) {
		case int64:
			return val
		case int:
			return int64(val)
		case float64:
			return int64(val)
		}
	}
	return 0
}

func getStringMap(m map[string]interface{}, key string) map[string]string {
	res := make(map[string]string)
	if v, ok := m[key]; ok {
		if mm, ok := v.(map[string]interface{}); ok {
			for k, vv := range mm {
				if s, ok := vv.(string); ok {
					res[k] = s
				}
			}
		}
	}
	return res
}

func getFromSecret(sec *corev1.Secret, key string, fallback string) string {
	if key == "" {
		key = fallback
	}
	if sec == nil {
		return ""
	}
	if val, ok := sec.Data[key]; ok {
		return string(val)
	}
	return ""
}
