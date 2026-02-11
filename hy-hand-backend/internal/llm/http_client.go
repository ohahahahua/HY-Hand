package llm

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/proxy"
)

// normalizeProxyURL 规范化代理地址
// [做什么] 自动为缺少协议前缀的代理地址补全 http://
// [关键逻辑] 用户可以输入 192.168.1.3:7897 或 http://192.168.1.3:7897，两者等效
// [陷阱提示] 如果用户需要 socks5 代理，必须显式指定 socks5:// 前缀
func normalizeProxyURL(proxyURL string) string {
	proxyURL = strings.TrimSpace(proxyURL)
	if proxyURL == "" {
		return ""
	}

	// 已有协议前缀，直接返回
	if strings.Contains(proxyURL, "://") {
		return proxyURL
	}

	// 没有协议前缀，默认补全 http://
	return "http://" + proxyURL
}

// NewHTTPClient 根据配置创建 HTTP 客户端
// [做什么] 创建一个可选带代理的 HTTP 客户端
// [关键逻辑] 支持 HTTP(S) 和 SOCKS5 两种代理协议；proxyURL 为空时返回普通客户端；
//
//	支持省略协议前缀（如 192.168.1.3:7897 自动解析为 http://192.168.1.3:7897）
//
// [陷阱提示] SOCKS5 代理使用 golang.org/x/net/proxy，需确保依赖已安装
func NewHTTPClient(proxyURL string, timeout time.Duration) (*http.Client, error) {
	proxyURL = normalizeProxyURL(proxyURL)
	if proxyURL == "" {
		return &http.Client{Timeout: timeout}, nil
	}

	parsedURL, err := url.Parse(proxyURL)
	if err != nil {
		return nil, fmt.Errorf("invalid proxy URL %q: %w", proxyURL, err)
	}

	switch parsedURL.Scheme {
	case "http", "https":
		// HTTP/HTTPS 代理：通过 Transport.Proxy 设置
		transport := &http.Transport{
			Proxy: http.ProxyURL(parsedURL),
		}
		return &http.Client{
			Transport: transport,
			Timeout:   timeout,
		}, nil

	case "socks5", "socks5h":
		// SOCKS5 代理：通过 golang.org/x/net/proxy 设置
		dialer, err := proxy.FromURL(parsedURL, proxy.Direct)
		if err != nil {
			return nil, fmt.Errorf("failed to create SOCKS5 dialer from %q: %w", proxyURL, err)
		}
		transport := &http.Transport{
			Dial: dialer.Dial,
		}
		return &http.Client{
			Transport: transport,
			Timeout:   timeout,
		}, nil

	default:
		return nil, fmt.Errorf("unsupported proxy scheme %q (supported: http, https, socks5)", parsedURL.Scheme)
	}
}
