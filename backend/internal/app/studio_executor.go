package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type studioNode struct {
	Class  string         `json:"class_type"`
	Inputs map[string]any `json:"inputs"`
}
type studioGraph map[string]studioNode
type studioComfy struct {
	endpoint string
	client   *http.Client
}

func (c studioComfy) request(ctx context.Context, route, content string, body io.Reader, limit int64) ([]byte, error) {
	method := http.MethodGet
	if body != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, c.endpoint+route, body)
	if err != nil {
		return nil, err
	}
	if content != "" {
		req.Header.Set("Content-Type", content)
	}
	res, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var result struct {
			Error struct {
				Message string
				Details string
			}
		}
		_ = json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&result)
		return nil, fmt.Errorf("ComfyUI %s (%d) %s %.180s", req.URL.Path, res.StatusCode, result.Error.Message, result.Error.Details)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if int64(len(b)) > limit {
		return nil, errors.New("工作流输出过大")
	}
	return b, err
}

func (s *Service) studioUpload(ctx context.Context, c studioComfy, kind string, m providerMedia) (string, error) {
	mimeType, data, err := s.decodeDataURL(m.DataURL)
	if err != nil {
		return "", err
	}
	ext := studioMediaExt(kind, mimeType, data)
	if ext == "" {
		return "", fmt.Errorf("参考文件类型与 %s 不符或格式未支持", kind)
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("image", newID()+"."+ext)
	if err != nil {
		return "", err
	}
	if _, err = part.Write(data); err != nil {
		return "", err
	}
	if err = w.WriteField("subfolder", "Ahab"); err != nil {
		return "", err
	}
	if err = w.Close(); err != nil {
		return "", err
	}
	b, err := c.request(ctx, "/upload/image", w.FormDataContentType(), &buf, 1<<20)
	if err != nil {
		return "", err
	}
	var resp struct{ Name, Subfolder string }
	if json.Unmarshal(b, &resp) != nil || resp.Name == "" || resp.Subfolder != "Ahab" || resp.Name != path.Base(resp.Name) {
		return "", errors.New("参考文件上传失败")
	}
	return path.Join(resp.Subfolder, resp.Name), nil
}

// Studio dimensions must follow the presets offered by studioRequest. For old
// projects without a resolution use the native graph without changing it.
func studioDimensions(v map[string]any, in canvasGenerationInput) (int, int) {
	w, _ := v["width"].(float64)
	h, _ := v["height"].(float64)
	size := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(in.Config.Size)), "×", "x")
	var a, b int
	if in.Mode == "video" {
		width, height := int(w), int(h)
		switch strings.TrimSuffix(strings.ToLower(strings.TrimSpace(in.Config.VQuality)), "p") {
		case "352":
			width, height = 608, 352
		case "480":
			width, height = 864, 480
		case "608":
			width, height = 1088, 608
		case "768":
			width, height = 1344, 768
		case "1080":
			width, height = 1920, 1080
		case "1440", "2k":
			width, height = 2560, 1440
		}
		switch size {
		case "9:16":
			return height, width
		case "4:3":
			return (height*4/3 + 16) / 32 * 32, height
		case "3:4":
			return height, (height*4/3 + 16) / 32 * 32
		case "1:1":
			return height, height
		}
		return width, height
	}
	if _, err := fmt.Sscanf(size, "%dx%d", &a, &b); err == nil && a >= 256 && b >= 256 && a <= 2048 && b <= 2048 {
		return a / 16 * 16, b / 16 * 16
	}
	edge := 1024
	switch strings.ToLower(strings.TrimSpace(in.Config.ImageResolution)) {
	case "1.5k":
		edge = 1536
	case "2k":
		edge = 2048
	}
	if _, err := fmt.Sscanf(size, "%d:%d", &a, &b); err != nil || a <= 0 || b <= 0 || a > 100 || b > 100 {
		return int(w), int(h)
	}
	// 1024x576 falls below the catalog's 655360 pixel minimum. Keep a true
	// 16:9 aspect ratio on both 16-pixel axes for the landscape/portrait pair.
	if edge == 1024 && (a == 16 && b == 9 || a == 9 && b == 16) {
		edge = 1280
	}
	if a < b {
		return max(16, edge*a/b/16*16), edge
	}
	return edge, max(16, edge*b/a/16*16)
}

func studioBuild(f studioFlow, key string, in canvasGenerationInput, files []string) (studioGraph, error) {
	var graph studioGraph
	if err := json.Unmarshal(f.Graph, &graph); err != nil {
		return nil, err
	}
	if studioRequest(key, f).Capability != in.Mode {
		return nil, errors.New("工作流与生成类型不匹配")
	}
	if in.Mode == "audio" {
		return studioAudioGraph(graph, key, in, files)
	}
	if in.Mode == "video" {
		return studioVideoGraph(graph, f.Pika, key, in, files)
	}
	if len(in.ReferenceVideos)+len(in.ReferenceAudios) > 0 || in.Mask != nil {
		return nil, errors.New("该工作流仅接收文本和图片")
	}
	if in.Mode == "image" {
		if strings.Contains(f.File, "图像编辑") {
			if len(files) == 0 || len(files) > 4 {
				return nil, errors.New("图像编辑需要 1 至 4 张参考图")
			}
		} else if len(files) > 0 {
			return nil, errors.New("请切换到图像编辑工作流后使用参考图")
		}
	}
	if len(files) > 7 {
		return nil, errors.New("最多支持 7 张参考图")
	}
	refs := map[int][]any{}
	for i, file := range files {
		id := "reference" + strconv.Itoa(i)
		graph[id] = studioNode{"LoadImage", map[string]any{"image": file}}
		refs[i] = []any{id, 0}
	}
	seed := binary.LittleEndian.Uint64(randBytes()) >> 12
	for _, n := range graph {
		v := n.Inputs
		for _, k := range []string{"seed", "noise_seed"} {
			if _, ok := v[k]; ok {
				v[k] = seed
			}
		}
		switch n.Class {
		case "TextEncodeQwenImage21":
			v["prompt"] = in.Prompt
			for i, link := range refs {
				v[fmt.Sprintf("images.image_%d", i+1)] = link
			}
		case "EmptyLatentImage", "ImageScale":
			v["width"], v["height"] = studioDimensions(v, in)
		case "ZealmanLLM_Generate":
			system, prompt, err := studioConversation(in)
			if err != nil {
				return nil, err
			}
			v["提示词"] = prompt
			v["系统提示词"] = firstNonEmpty(in.studioSystem, system)
			v["seed"] = seed % 2147483647
			for i, link := range refs {
				field := "图片"
				if i > 0 {
					field += strconv.Itoa(i + 1)
				}
				v[field] = link
			}
		}
	}
	return graph, nil
}
func randBytes() []byte { var b [8]byte; _, _ = rand.Read(b[:]); return b[:] }

func (s *Service) runStudioWorkflow(ctx context.Context, in canvasGenerationInput) (map[string]any, error) {
	key := providerChannelModelKey(in.Config)
	flow, ok := studioFlows()[key]
	if !ok {
		return nil, errors.New("镜像工作流不存在")
	}
	cat, err := scanStudioCatalog(ctx, strings.TrimSpace(os.Getenv("AHAB_COMFYUI_URL")))
	if err != nil {
		return nil, err
	}
	if cat.Endpoint == "" {
		return nil, errors.New("未连接本机 ComfyUI")
	}
	dir := "workflows"
	if in.Mode == "text" {
		dir = "LLM"
	}
	found := false
	for _, file := range cat.Entries[dir] {
		if path.Base(file) == flow.File {
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("镜像中未找到 %s，请检查 ComfyUI 服务和工作流目录", flow.title())
	}
	c := studioComfy{cat.Endpoint, &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if id := resumedProviderRequestID(ctx); id != "" {
		return c.wait(ctx, id, in)
	}
	files := make([]string, len(in.ReferenceImages)+len(in.ReferenceVideos)+len(in.ReferenceAudios))
	if _, err := studioBuild(flow, key, in, files); err != nil {
		return nil, err
	}
	index := 0
	for _, group := range []struct {
		kind string
		refs []providerMedia
	}{{"image", in.ReferenceImages}, {"video", in.ReferenceVideos}, {"audio", in.ReferenceAudios}} {
		for _, m := range group.refs {
			file, err := s.studioUpload(ctx, c, group.kind, m)
			if err != nil {
				return nil, err
			}
			files[index] = file
			index++
		}
	}
	graph, err := studioBuild(flow, key, in, files)
	if err != nil {
		return nil, err
	}
	result, err := s.executeStudioGraph(ctx, c, graph, in)
	// A malformed LLM turn produced no tool action. Retry only the planning
	// response once, never media generation or an already accepted tool.
	if in.Mode != "text" || in.AgentRequests == nil || !errors.Is(err, errStudioToolFormat) || ctx.Err() != nil {
		return result, err
	}
	for _, n := range graph {
		if prompt, ok := n.Inputs["提示词"].(string); ok {
			n.Inputs["提示词"] = prompt + "\n上一轮工具格式错误，未执行任何操作。请重新给出本轮决定。" + studioToolRule
			n.Inputs["温度"] = 0.1
			n.Inputs["seed"] = binary.LittleEndian.Uint64(randBytes()) % 2147483647
		}
	}
	return s.executeStudioGraph(ctx, c, graph, in)
}

func (s *Service) executeStudioGraph(ctx context.Context, c studioComfy, graph studioGraph, in canvasGenerationInput) (map[string]any, error) {
	submission := studioSubmission(ctx, graph, in)
	if stop := c.openTextStream(ctx, submission, in); stop != nil {
		defer stop()
	}
	body, err := json.Marshal(submission)
	if err != nil {
		return nil, err
	}
	b, err := c.request(ctx, "/prompt", "application/json", bytes.NewReader(body), 1<<20)
	if err != nil {
		return nil, err
	}
	var job struct {
		ID string `json:"prompt_id"`
	}
	if json.Unmarshal(b, &job) != nil || job.ID == "" {
		return nil, errors.New("ComfyUI 未返回任务 ID")
	}
	id := job.ID
	if err = s.recordWorkflowProviderRequest(ctx, id, "comfyui", nil); err != nil {
		return nil, err
	}
	return c.wait(ctx, id, in)
}

type studioOutput struct {
	Text                                []string
	Images, Videos, Gifs, Audio, Audios []struct{ Filename, Subfolder, Type string }
}

func (c studioComfy) wait(ctx context.Context, id string, in canvasGenerationInput) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Minute)
	defer cancel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
		b, err := c.request(ctx, "/history/"+url.PathEscape(id), "", nil, 32<<20)
		if err != nil {
			return nil, err
		}
		var history map[string]struct {
			Status struct {
				Status    string `json:"status_str"`
				Completed bool
			}
			Outputs map[string]studioOutput
		}
		if err = json.Unmarshal(b, &history); err != nil {
			return nil, err
		}
		job, ok := history[id]
		if !ok {
			continue
		}
		if job.Status.Status == "error" {
			return nil, fmt.Errorf("ComfyUI 运行失败，任务 %s", id)
		}
		if !job.Status.Completed {
			continue
		}
		for _, out := range job.Outputs {
			if in.Mode == "text" && len(out.Text) > 0 {
				return studioTextResult(in, strings.Join(out.Text, "\n"))
			}
			if in.Mode == "text" {
				continue
			}
			outputs := append(append(out.Images, out.Videos...), out.Gifs...)
			if in.Mode == "audio" {
				outputs = append(out.Audio, out.Audios...)
			}
			for _, f := range outputs {
				if f.Type != "output" || f.Filename == "" {
					continue
				}
				q := url.Values{"filename": {f.Filename}, "subfolder": {f.Subfolder}, "type": {"output"}}
				data, err := c.request(ctx, "/view?"+q.Encode(), "", nil, 512<<20)
				if err != nil {
					return nil, err
				}
				mime := http.DetectContentType(data)
				if in.Mode == "audio" {
					if bytes.HasPrefix(data, []byte("fLaC")) {
						mime = "audio/flac"
					}
					if len(data) >= 2 && (bytes.HasPrefix(data, []byte("ID3")) || data[0] == 255 && data[1]&224 == 224) {
						mime = "audio/mpeg"
					}
					if strings.HasPrefix(mime, "audio/") {
						return map[string]any{"mode": "audio", "audio": workflowOutputValue(mime, data)}, nil
					}
				}
				if in.Mode == "video" && strings.HasPrefix(mime, "video/") {
					return map[string]any{"mode": "video", "video": workflowOutputValue(mime, data)}, nil
				}
				if in.Mode == "image" && strings.HasPrefix(mime, "image/") {
					return map[string]any{"mode": "image", "images": []any{workflowOutputValue(mime, data)}}, nil
				}
			}
		}
		return nil, errors.New("工作流已结束，未找到匹配的输出文件")
	}
}

func studioConversation(in canvasGenerationInput) (string, string, error) {
	if in.AgentRequests == nil {
		if len(in.TextHistory) == 0 {
			return "你是 Ahab 创作台的制作助手。", in.Prompt, nil
		}
		b, err := json.Marshal(in.TextHistory)
		return "你是 Ahab 创作台的制作助手。", string(b) + "\n" + in.Prompt, err
	}
	a := in.AgentRequests.Canonical
	if a == nil {
		return "", "", errors.New("Agent 缺少对话内容")
	}
	definitions := make([]map[string]any, 0, len(a.Tools))
	for _, tool := range a.Tools {
		if fn, ok := tool["function"].(map[string]any); ok {
			definitions = append(definitions, fn)
		} else {
			definitions = append(definitions, tool)
		}
	}
	tools, err := json.Marshal(definitions)
	if err != nil {
		return "", "", err
	}
	system := a.SystemPrompt
	if len(a.Tools) > 0 {
		system += "\n可用工具定义 " + string(tools) + "\n" + studioToolRule
	}
	msgs := make([]map[string]any, 0, len(a.Messages))
	for _, m := range a.Messages {
		copy := map[string]any{}
		for k, v := range m {
			copy[k] = v
		}
		if blocks, ok := m["content"].([]any); ok {
			var text []string
			for _, b := range blocks {
				block, _ := b.(map[string]any)
				if x, ok := block["text"].(string); ok {
					text = append(text, x)
				} else {
					text = append(text, "[图片]")
				}
			}
			copy["content"] = strings.Join(text, "\n")
		}
		msgs = append(msgs, copy)
	}
	history, err := json.Marshal(msgs)
	if len(a.Tools) > 0 {
		history = append(history, "\n"+studioToolRule...)
	}
	return system, "以下按时间顺序给出对话和工具结果。请回答最后的用户请求。\n" + string(history), err
}

const studioToolRule = `需要调用工具时，整条回复只写一行 <tool_call>{"name":"工具名","arguments":{}}</tool_call>。标签内是完整 JSON 对象。使用工具定义中的 name 与参数，不要写 function 标签、代码块或模拟工具结果。一次只请求一个工具。如果已完成要求，直接用用户的语言答复，不重复执行。`

var errStudioToolFormat = errors.New("Qwen 返回的工具调用格式不完整")
var studioCallRE = regexp.MustCompile(`(?s)<tool_call>\s*(\{.*?\})\s*</tool_call>`)

// Qwen can emit a flat tool, a function name, or a chat-completions
// function envelope. Reject ambiguous envelopes before the per-turn allowlist.
func studioParseTool(raw string) (string, map[string]any, error) {
	var c struct {
		Name      string
		Function  json.RawMessage
		Arguments json.RawMessage
	}
	invalid := errStudioToolFormat
	if json.Unmarshal([]byte(raw), &c) != nil {
		return "", nil, invalid
	}
	if len(c.Function) > 0 {
		var alias string
		if json.Unmarshal(c.Function, &alias) == nil {
			if alias == "" || (c.Name != "" && c.Name != alias) {
				return "", nil, invalid
			}
			c.Name = alias
		} else {
			var fn struct {
				Name      string
				Arguments json.RawMessage
			}
			if c.Name != "" || len(c.Arguments) > 0 || json.Unmarshal(c.Function, &fn) != nil {
				return "", nil, invalid
			}
			c.Name, c.Arguments = fn.Name, fn.Arguments
		}
	}
	if c.Name == "" {
		return "", nil, errStudioToolFormat
	}
	var quoted string
	if json.Unmarshal(c.Arguments, &quoted) == nil {
		c.Arguments = []byte(quoted)
	}
	var args map[string]any
	if json.Unmarshal(c.Arguments, &args) != nil || args == nil {
		return "", nil, invalid
	}
	return c.Name, args, nil
}

func studioTextResult(in canvasGenerationInput, text string) (map[string]any, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errors.New("Qwen 未返回内容")
	}
	result := map[string]any{"mode": "text", "text": text}
	if in.AgentRequests == nil || in.AgentRequests.Canonical == nil {
		return result, nil
	}
	calls := []map[string]any{}
	parts := studioCallRE.FindAllStringSubmatch(text, -1)
	if len(parts) > 1 || strings.Count(text, "<tool_call>") != len(parts) || strings.Count(text, "</tool_call>") != len(parts) {
		return nil, errStudioToolFormat
	}
	for _, part := range parts {
		name, arguments, err := studioParseTool(part[1])
		if err != nil {
			return nil, err
		}
		allowed := false
		for _, tool := range in.AgentRequests.Canonical.Tools {
			fn, _ := tool["function"].(map[string]any)
			if fn["name"] == name || tool["name"] == name {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, errors.New("Qwen 请求了本轮未提供的工具")
		}
		args, _ := json.Marshal(arguments)
		calls = append(calls, map[string]any{"type": "function", "id": "call_" + newID(), "function": map[string]any{"name": name, "arguments": string(args)}})
	}
	if len(calls) > 0 {
		result["text"] = strings.TrimSpace(studioCallRE.ReplaceAllString(text, ""))

	}
	result["toolCalls"] = calls
	return result, nil
}
