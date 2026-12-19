package llm

// llm_test.go：出站客户端的协议层测试——用 httptest 桩验证请求路径、鉴权头、
// 错误体抽取与超时兜底；不依赖任何外部服务。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestChatTLSSkipVerify：自签证书默认拒绝；显式开启 SkipTLSVerify 后放行。
func TestChatTLSSkipVerify(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()

	if _, err := NewClient().Chat(context.Background(), Config{BaseURL: srv.URL, Model: "m"},
		[]Message{{Role: "user", Content: "hi"}}); err == nil {
		t.Fatal("未开启 SkipTLSVerify 时自签证书应被拒绝")
	}
	out, err := NewClient().Chat(context.Background(), Config{
		BaseURL: srv.URL, Model: "m", SkipTLSVerify: true,
	}, []Message{{Role: "user", Content: "hi"}})
	if err != nil || out != "ok" {
		t.Fatalf("开启 SkipTLSVerify 后应成功: %q %v", out, err)
	}
}

func TestChatSuccess(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"pong"}}]}`))
	}))
	defer srv.Close()

	out, err := NewClient().Chat(context.Background(), Config{
		BaseURL: srv.URL + "/v1/", APIKey: "sk-test", Model: "m1", Temperature: 0.3,
	}, []Message{{Role: "user", Content: "ping"}})
	if err != nil {
		t.Fatalf("调用应成功: %v", err)
	}
	if out != "pong" {
		t.Fatalf("应返回首个候选文本，实际 %q", out)
	}
	if gotPath != "/v1/chat/completions" {
		t.Fatalf("路径拼接错误（末尾斜杠应被归一）：%s", gotPath)
	}
	if gotAuth != "Bearer sk-test" {
		t.Fatalf("Authorization 头应为 Bearer Key，实际 %q", gotAuth)
	}
	if gotBody.Model != "m1" || gotBody.Temperature != 0.3 || len(gotBody.Messages) != 1 {
		t.Fatalf("请求体不符合预期: %+v", gotBody)
	}
}

func TestChatCustomHeaders(t *testing.T) {
	var got map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = map[string]string{
			"X-Org-Id": r.Header.Get("X-Org-Id"),
			"X-Client": r.Header.Get("X-Client"),
			"Auth":     r.Header.Get("Authorization"),
			"CT":       r.Header.Get("Content-Type"),
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()

	if _, err := NewClient().Chat(context.Background(), Config{
		BaseURL: srv.URL, Model: "m", APIKey: "sk-real",
		Headers: map[string]string{
			"X-Org-Id": "acme", "X-Client": "chalkline",
			// 保留头应被忽略（app 层已拒绝，这里兜底）。
			"Authorization": "Bearer forged", "Content-Type": "text/plain",
		},
	}, []Message{{Role: "user", Content: "hi"}}); err != nil {
		t.Fatalf("调用应成功: %v", err)
	}
	if got["X-Org-Id"] != "acme" || got["X-Client"] != "chalkline" {
		t.Fatalf("自定义头应出站: %+v", got)
	}
	if got["Auth"] != "Bearer sk-real" {
		t.Fatalf("Authorization 不应被自定义头覆盖: %q", got["Auth"])
	}
	if got["CT"] != "application/json" {
		t.Fatalf("Content-Type 不应被自定义头覆盖: %q", got["CT"])
	}
}

func TestChatNoAPIKeyOmitsAuth(t *testing.T) {
	var hasAuth bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, hasAuth = r.Header["Authorization"]
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()

	if _, err := NewClient().Chat(context.Background(), Config{BaseURL: srv.URL, Model: "m"},
		[]Message{{Role: "user", Content: "hi"}}); err != nil {
		t.Fatalf("无 Key（本地 Ollama）应可用: %v", err)
	}
	if hasAuth {
		t.Fatal("未配置 Key 时不应带 Authorization 头")
	}
}

func TestChatErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid api key","type":"auth"}}`))
	}))
	defer srv.Close()

	_, err := NewClient().Chat(context.Background(), Config{BaseURL: srv.URL, Model: "m"},
		[]Message{{Role: "user", Content: "hi"}})
	if err == nil {
		t.Fatal("401 应报错")
	}
	if !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "invalid api key") {
		t.Fatalf("错误信息应含状态码与服务端说明，实际 %q", err.Error())
	}
}

func TestChatErrorBodyNonJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("upstream is down"))
	}))
	defer srv.Close()

	_, err := NewClient().Chat(context.Background(), Config{BaseURL: srv.URL, Model: "m"},
		[]Message{{Role: "user", Content: "hi"}})
	if err == nil || !strings.Contains(err.Error(), "upstream is down") {
		t.Fatalf("非 JSON 错误体应原样透出，实际 %v", err)
	}
}

func TestChatMissingRequired(t *testing.T) {
	if _, err := NewClient().Chat(context.Background(), Config{Model: "m"}, nil); err == nil {
		t.Fatal("缺 baseUrl 应报错")
	}
	if _, err := NewClient().Chat(context.Background(), Config{BaseURL: "https://x"}, nil); err == nil {
		t.Fatal("缺 model 应报错")
	}
}

func TestPingRespectsTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()

	if err := NewClient().Ping(context.Background(), Config{
		BaseURL: srv.URL, Model: "m", Timeout: 20 * time.Millisecond,
	}); err == nil {
		t.Fatal("超时应报错")
	}
}

func TestPingInjectsDefaultMaxTokens(t *testing.T) {
	var body chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()

	if err := NewClient().Ping(context.Background(), Config{BaseURL: srv.URL, Model: "m"}); err != nil {
		t.Fatalf("Ping 应成功: %v", err)
	}
	if body.MaxTokens != 1 {
		t.Fatalf("探测应限制 max_tokens=1，实际 %d", body.MaxTokens)
	}
}
