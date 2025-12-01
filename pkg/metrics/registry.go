package metrics

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Handler 返回Prometheus HTTP处理器
func Handler() http.Handler {
	return promhttp.Handler()
}

// StartServer 启动Prometheus指标服务器
func StartServer(addr string) error {
	http.Handle("/metrics", Handler())
	return http.ListenAndServe(addr, nil)
}

