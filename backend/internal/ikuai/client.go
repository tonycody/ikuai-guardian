package ikuai

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	APIBase        = "/api/v4.0"
	defaultTimeout = 15 * time.Second
)

// Client 是面向爱快 4.0 本地 REST API (/api/v4.0) 的客户端适配层。
type Client struct {
	BaseURL string
	Token   string
	http    *http.Client
}

type APIErrorDetail struct {
	Field string `json:"field"`
	Type  string `json:"type"`
	Msg   string `json:"msg"`
}

type APIError struct {
	Code    int              `json:"code"`
	Message string           `json:"message"`
	Details []APIErrorDetail `json:"details,omitempty"`
}

func (e *APIError) Error() string {
	s := fmt.Sprintf("ikuai api error [%d]: %s", e.Code, e.Message)
	for _, d := range e.Details {
		s += fmt.Sprintf(" (%s: %s)", d.Field, d.Msg)
	}
	return s
}

// DiscoveredClient 表示从爱快 4.0 拉取到的终端设备信息。
type DiscoveredClient struct {
	IPAddr     string `json:"ip_addr"`
	MAC        string `json:"mac"`
	Hostname   string `json:"hostname"`
	Interface  string `json:"interface"`
	ClientType string `json:"client_type"`
	Comment    string `json:"comment"`
	Upload     int64  `json:"upload"`
	Download   int64  `json:"download"`
	IsOnline   bool   `json:"is_online"`
}

// TimeItem 表示爱快规则中的单条自定义时间段。
type TimeItem struct {
	Type      string `json:"type"` // weekly | date
	Weekdays  string `json:"weekdays,omitempty"`
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
	Comment   string `json:"comment"`
}

func NewClient(baseURL, token string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		Token:   strings.TrimSpace(token),
		http: &http.Client{
			Timeout: defaultTimeout,
			Transport: &http.Transport{
				TLSClientConfig:     &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // 路由器本地管理口常为自签名证书
				MaxIdleConns:        16,
				MaxIdleConnsPerHost: 4,
				IdleConnTimeout:     10 * time.Second,
			},
		},
	}
}

func (c *Client) Get(ctx context.Context, path string, params map[string]string) (json.RawMessage, error) {
	fullURL := c.BaseURL + APIBase + path
	if len(params) > 0 {
		q := url.Values{}
		for k, v := range params {
			q.Set(k, v)
		}
		fullURL += "?" + q.Encode()
	}
	return c.do(ctx, http.MethodGet, fullURL, nil)
}

func (c *Client) Post(ctx context.Context, path string, body any) (json.RawMessage, error) {
	return c.do(ctx, http.MethodPost, c.BaseURL+APIBase+path, body)
}

func (c *Client) Put(ctx context.Context, path string, body any) (json.RawMessage, error) {
	return c.do(ctx, http.MethodPut, c.BaseURL+APIBase+path, body)
}

func (c *Client) Patch(ctx context.Context, path string, body any) (json.RawMessage, error) {
	return c.do(ctx, http.MethodPatch, c.BaseURL+APIBase+path, body)
}

func (c *Client) Delete(ctx context.Context, path string) (json.RawMessage, error) {
	return c.do(ctx, http.MethodDelete, c.BaseURL+APIBase+path, nil)
}

func (c *Client) Ping(ctx context.Context) (json.RawMessage, error) {
	return c.Get(ctx, "/monitoring/system", nil)
}

func (c *Client) GetMacMode(ctx context.Context) (json.RawMessage, error) {
	return c.Get(ctx, "/security/mac-mode", nil)
}

// ListOnlineClients 仅拉取爱快 4.0 在线 IPv4 终端列表（用于高频轮询，避免无谓请求 clients-offline）。
func (c *Client) ListOnlineClients(ctx context.Context, limit int) ([]DiscoveredClient, error) {
	if limit <= 0 {
		limit = 200
	}
	params := map[string]string{
		"page":  "1",
		"limit": strconv.Itoa(limit),
	}
	onlineRaw, err := c.Get(ctx, "/monitoring/clients-online", params)
	if err != nil {
		return nil, err
	}
	onlineList := parseClientsList(onlineRaw, true)
	result := make([]DiscoveredClient, 0, len(onlineList))
	for _, item := range onlineList {
		mac := strings.ToUpper(strings.TrimSpace(item.MAC))
		if mac == "" {
			continue
		}
		item.MAC = mac
		result = append(result, item)
	}
	return result, nil
}

// ListClientsTrafficSummary 拉取爱快 4.0 终端累计流量汇总（按大写 MAC 聚合总字节数），
// 用于计算过去 1 分钟内的真实平均速率（Δbytes / Δt），避免瞬时采样盲区与待机单秒尖峰误判。
func (c *Client) ListClientsTrafficSummary(ctx context.Context, limit int) (map[string]int64, error) {
	if limit <= 0 {
		limit = 300
	}
	raw, err := c.Get(ctx, "/monitoring/clients-traffic-summary", map[string]string{
		"page":  "1",
		"limit": strconv.Itoa(limit),
	})
	if err != nil {
		return nil, err
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		var wrapped struct {
			Data []map[string]any `json:"data"`
			List []map[string]any `json:"list"`
		}
		if err2 := json.Unmarshal(raw, &wrapped); err2 == nil {
			if len(wrapped.Data) > 0 {
				rows = wrapped.Data
			} else {
				rows = wrapped.List
			}
		}
	}
	totals := make(map[string]int64, len(rows))
	for _, r := range rows {
		mac := strings.ToUpper(strings.TrimSpace(toString(r["mac"])))
		if mac == "" {
			continue
		}
		total := toInt64(r["sum_total"])
		if total <= 0 {
			total = toInt64(r["sum_total_up"]) + toInt64(r["sum_total_down"])
		}
		if total <= 0 {
			total = toInt64(r["total_up"]) + toInt64(r["total_down"])
		}
		totals[mac] += total
	}
	return totals, nil
}

// ListClients 拉取爱快 4.0 在线与离线 IPv4 客户端并按 MAC 去重合并。
func (c *Client) ListClients(ctx context.Context, limit int) ([]DiscoveredClient, error) {
	if limit <= 0 {
		limit = 200
	}
	params := map[string]string{
		"page":  "1",
		"limit": strconv.Itoa(limit),
	}

	onlineRaw, err := c.Get(ctx, "/monitoring/clients-online", params)
	if err != nil {
		return nil, err
	}
	onlineList := parseClientsList(onlineRaw, true)

	// 离线列表为可选增强，失败不阻断在线设备展示
	offlineRaw, offErr := c.Get(ctx, "/monitoring/clients-offline", params)
	var offlineList []DiscoveredClient
	if offErr == nil {
		offlineList = parseClientsList(offlineRaw, false)
	}

	seen := make(map[string]struct{}, len(onlineList)+len(offlineList))
	result := make([]DiscoveredClient, 0, len(onlineList)+len(offlineList))
	for _, item := range onlineList {
		mac := strings.ToUpper(strings.TrimSpace(item.MAC))
		if mac == "" {
			continue
		}
		item.MAC = mac
		seen[mac] = struct{}{}
		result = append(result, item)
	}
	for _, item := range offlineList {
		mac := strings.ToUpper(strings.TrimSpace(item.MAC))
		if mac == "" {
			continue
		}
		if _, exists := seen[mac]; exists {
			continue
		}
		item.MAC = mac
		seen[mac] = struct{}{}
		result = append(result, item)
	}
	return result, nil
}

func parseClientsList(raw json.RawMessage, isOnline bool) []DiscoveredClient {
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		var wrapped struct {
			Data []map[string]any `json:"data"`
			List []map[string]any `json:"list"`
		}
		if err2 := json.Unmarshal(raw, &wrapped); err2 == nil {
			if len(wrapped.Data) > 0 {
				rows = wrapped.Data
			} else {
				rows = wrapped.List
			}
		}
	}

	out := make([]DiscoveredClient, 0, len(rows))
	for _, m := range rows {
		mac := toString(m["mac"])
		if mac == "" {
			continue
		}
		out = append(out, DiscoveredClient{
			IPAddr:     toString(m["ip_addr"]),
			MAC:        strings.ToUpper(mac),
			Hostname:   toString(m["hostname"]),
			Interface:  toString(m["interface"]),
			ClientType: toString(m["client_type"]),
			Comment:    toString(m["comment"]),
			Upload:     toInt64(m["upload"]),
			Download:   toInt64(m["download"]),
			IsOnline:   isOnline,
		})
	}
	return out
}

// sanitizeComment 清洗爱快 4.0 备注字段，过滤空格与 [ ] = 等会导致固件返回 2005 Invalid characters 的字符。
func sanitizeComment(s string) string {
	var b strings.Builder
	count := 0
	for _, r := range s {
		if count >= 60 {
			break
		}
		if r == ' ' {
			b.WriteRune('_')
			count++
			continue
		}
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '_' || r == '-' || (r >= 0x4e00 && r <= 0x9fff) {
			b.WriteRune(r)
			count++
		}
	}
	return b.String()
}

// CreateMacRule 创建爱快 MAC 访问控制规则（黑名单模式下实现断网/宵禁）。
func (c *Client) CreateMacRule(ctx context.Context, tagname, mac, comment string, enabled bool, timeItems []TimeItem) (string, error) {
	en := "no"
	if enabled {
		en = "yes"
	}
	body := map[string]any{
		"tagname": tagname,
		"mac":     mac,
		"enabled": en,
		"expires": 0,
		"comment": sanitizeComment(comment),
		"time": map[string]any{
			"custom": timeItems,
			"object": []any{},
		},
	}
	raw, err := c.Post(ctx, "/security/mac-rules", body)
	if err != nil {
		return "", err
	}
	return extractRowID(raw), nil
}

func (c *Client) ToggleMacRule(ctx context.Context, ruleID string, enabled bool) error {
	en := "no"
	if enabled {
		en = "yes"
	}
	_, err := c.Patch(ctx, "/security/mac-rules/"+ruleID, map[string]string{"enabled": en})
	return err
}

func (c *Client) DeleteMacRule(ctx context.Context, ruleID string) error {
	_, err := c.Delete(ctx, "/security/mac-rules/"+ruleID)
	return err
}

// CreateQoSMacRule 创建爱快基于 MAC 的限速规则（单位 Kbps）。
func (c *Client) CreateQoSMacRule(ctx context.Context, tagname, mac, iface string, uploadKbps, downloadKbps int, comment string, enabled bool, timeItems []TimeItem) (string, error) {
	en := "no"
	if enabled {
		en = "yes"
	}
	if iface == "" {
		iface = "all"
	}
	body := map[string]any{
		"tagname":   tagname,
		"interface": iface,
		"upload":    uploadKbps,
		"download":  downloadKbps,
		"enabled":   en,
		"comment":   sanitizeComment(comment),
		"type":      0,
		"ip_type":   "4",
		"mac_addr": map[string]any{
			"custom": []string{mac},
			"object": []any{},
		},
		"time": map[string]any{
			"custom": timeItems,
			"object": []any{},
		},
	}
	raw, err := c.Post(ctx, "/network/qos/mac", body)
	if err != nil {
		return "", err
	}
	return extractRowID(raw), nil
}

func (c *Client) ToggleQoSMacRule(ctx context.Context, ruleID string, enabled bool) error {
	en := "no"
	if enabled {
		en = "yes"
	}
	_, err := c.Patch(ctx, "/network/qos/mac/"+ruleID, map[string]string{"enabled": en})
	return err
}

func (c *Client) DeleteQoSMacRule(ctx context.Context, ruleID string) error {
	_, err := c.Delete(ctx, "/network/qos/mac/"+ruleID)
	return err
}

// RuleRef 表示爱快路由器上一条托管规则的实时索引（用于对账校验与按 ig_ 前缀逆向清理）。
type RuleRef struct {
	ID      string
	TagName string
	MAC     string
	Enabled bool
}

// ListMacRules 查询爱快 MAC 访问控制规则列表。
func (c *Client) ListMacRules(ctx context.Context, limit int) ([]RuleRef, error) {
	return c.listRuleRefs(ctx, "/security/mac-rules", limit)
}

// ListQoSMacRules 查询爱快 MAC QoS 限速规则列表。
func (c *Client) ListQoSMacRules(ctx context.Context, limit int) ([]RuleRef, error) {
	return c.listRuleRefs(ctx, "/network/qos/mac", limit)
}

func (c *Client) listRuleRefs(ctx context.Context, path string, limit int) ([]RuleRef, error) {
	if limit <= 0 {
		limit = 500
	}
	raw, err := c.Get(ctx, path, map[string]string{
		"page":  "1",
		"limit": strconv.Itoa(limit),
	})
	if err != nil {
		return nil, err
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		var wrapped struct {
			Data []map[string]any `json:"data"`
			List []map[string]any `json:"list"`
		}
		if err2 := json.Unmarshal(raw, &wrapped); err2 == nil {
			if len(wrapped.Data) > 0 {
				rows = wrapped.Data
			} else {
				rows = wrapped.List
			}
		}
	}
	refs := make([]RuleRef, 0, len(rows))
	for _, r := range rows {
		id := toString(r["id"])
		tag := toString(r["tagname"])
		if id != "" {
			enStr := strings.ToLower(toString(r["enabled"]))
			refs = append(refs, RuleRef{
				ID:      id,
				TagName: tag,
				MAC:     strings.ToUpper(toString(r["mac"])),
				Enabled: enStr == "yes" || enStr == "true" || enStr == "1",
			})
		}
	}
	return refs, nil
}

// CleanupManagedRules 逆向清理爱快路由器上所有满足 matcher 条件的托管规则（仅限 ig_ 前缀，绝不触碰用户自有规则）。
func (c *Client) CleanupManagedRules(ctx context.Context, matcher func(tagname string) bool) (deleted int, err error) {
	var errs []string

	macRules, err := c.ListMacRules(ctx, 500)
	if err != nil {
		errs = append(errs, "读取 MAC 规则失败: "+err.Error())
	} else {
		for _, r := range macRules {
			if strings.HasPrefix(r.TagName, "ig_") && matcher(r.TagName) {
				if delErr := c.DeleteMacRule(ctx, r.ID); delErr != nil {
					errs = append(errs, fmt.Sprintf("删除 MAC 规则 %s(%s) 失败: %v", r.TagName, r.ID, delErr))
				} else {
					deleted++
				}
			}
		}
	}

	qosRules, err := c.ListQoSMacRules(ctx, 500)
	if err != nil {
		errs = append(errs, "读取 QoS 规则失败: "+err.Error())
	} else {
		for _, r := range qosRules {
			if strings.HasPrefix(r.TagName, "ig_") && matcher(r.TagName) {
				if delErr := c.DeleteQoSMacRule(ctx, r.ID); delErr != nil {
					errs = append(errs, fmt.Sprintf("删除 QoS 规则 %s(%s) 失败: %v", r.TagName, r.ID, delErr))
				} else {
					deleted++
				}
			}
		}
	}

	if len(errs) > 0 {
		return deleted, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return deleted, nil
}

func extractRowID(raw json.RawMessage) string {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return ""
	}
	if v, ok := m["rowid"]; ok {
		return toString(v)
	}
	if v, ok := m["id"]; ok {
		return toString(v)
	}
	return ""
}

func toString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatInt(int64(x), 10)
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	case json.Number:
		return x.String()
	default:
		return ""
	}
}

func toInt64(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case int64:
		return x
	case int:
		return int64(x)
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	default:
		return 0
	}
}

func isStaleConnErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "eof") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "broken pipe")
}

func (c *Client) do(ctx context.Context, method, fullURL string, body any) (json.RawMessage, error) {
	var bodyBytes []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		bodyBytes = b
	}

	maxAttempts := 1
	if method != http.MethodPost {
		// 爱快嵌入式 Web 服务 Keep-Alive 超时较短，复用半关闭连接偶发 EOF，幂等请求自动清池重试 1 次
		maxAttempts = 2
	}

	var resp *http.Response
	var reqErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		var bodyReader io.Reader
		if bodyBytes != nil {
			bodyReader = bytes.NewReader(bodyBytes)
		}
		req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}

		resp, reqErr = c.http.Do(req)
		if reqErr == nil {
			break
		}
		if attempt+1 < maxAttempts && isStaleConnErr(reqErr) {
			c.http.CloseIdleConnections()
			continue
		}
		return nil, fmt.Errorf("request ikuai failed: %w", reqErr)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	cleaned := sanitizeNil(raw)
	var envelope struct {
		Code    int              `json:"code"`
		Message string           `json:"message"`
		Details []APIErrorDetail `json:"details"`
		Data    json.RawMessage  `json:"data"`
		Results json.RawMessage  `json:"results"`
		RowID   json.RawMessage  `json:"rowid"`
	}
	if err := json.Unmarshal(cleaned, &envelope); err != nil {
		return nil, fmt.Errorf("HTTP %d: non-JSON response", resp.StatusCode)
	}

	if resp.StatusCode >= 400 || (envelope.Code != 0 && envelope.Code != 20000) {
		msg := envelope.Message
		if msg == "" {
			msg = string(cleaned)
		}
		return nil, &APIError{Code: envelope.Code, Message: msg, Details: envelope.Details}
	}

	if len(envelope.Data) > 0 && string(envelope.Data) != "null" {
		return envelope.Data, nil
	}
	if len(envelope.Results) > 0 && string(envelope.Results) != "null" {
		return envelope.Results, nil
	}
	if len(envelope.RowID) > 0 && string(envelope.RowID) != "null" {
		return json.Marshal(map[string]any{"message": envelope.Message, "rowid": json.RawMessage(envelope.RowID)})
	}
	return json.RawMessage(`{"message":"ok"}`), nil
}

// sanitizeNil 将爱快部分固件输出的裸 nil 清洗为标准 JSON null（跳过字符串字面量内部）。
func sanitizeNil(body []byte) []byte {
	body = bytes.ReplaceAll(body, []byte("\r\n"), []byte("\n"))
	n := len(body)
	if n < 3 {
		return body
	}
	out := make([]byte, 0, n+8)
	inString := false
	for i := 0; i < n; i++ {
		c := body[i]
		if c == '\\' && inString && i+1 < n {
			out = append(out, c, body[i+1])
			i++
			continue
		}
		if c == '"' {
			inString = !inString
			out = append(out, c)
			continue
		}
		if inString {
			out = append(out, c)
			continue
		}
		if c == 'n' && i+2 < n && body[i+1] == 'i' && body[i+2] == 'l' {
			nextOK := i+3 >= n || !isIdent(body[i+3])
			prevOK := i == 0 || !isIdent(body[i-1])
			if prevOK && nextOK {
				out = append(out, 'n', 'u', 'l', 'l')
				i += 2
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

func isIdent(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}
