package capability

import (
	"regexp"
	"slices"
	"strings"
)

type apiPhrases struct {
	label   string
	english string // Phrases are separated by a vertical bar.
	han     string
}

// These aliases are local ranking hints for common API families. Unknown
// providers and resources still participate through their actual field text.
var apiProviders = []apiPhrases{
	{"github", "github|git hub", ""},
	{"openai", "openai|open ai|gpt", ""},
	{"google", "veo|gemini|imagen|lyria|google", "谷歌"},
	{"anthropic", "anthropic|claude", ""},
	{"fal", "fal|fal ai", ""},
	{"elevenlabs", "elevenlabs|eleven lab", ""},
	{"slack", "slack", ""},
	{"feishu", "feishu|fei shu|lark", "飞书"},
	{"dingtalk", "dingtalk|ding talk|dingding", "钉钉"},
	{"notion", "notion", ""},
	{"drive", "drive", ""},
	{"calendar", "calendar", ""},
}

var apiProviderProducts = []apiPhrases{
	{"drive", "google drive|google doc", "谷歌云盘"},
	{"calendar", "google calendar", "谷歌日历|google 日历"},
}

var apiResources = []apiPhrases{
	{"mesh", "3d mesh|three dimensional|cad mesh", "三维模型"},
	{"token", "token count|token usage|count token|count input", "token 数|统计"},
	{"embedding", "embedding|numeric vector|float vector", "向量"},
	{"transcript", "transcript|transcription|transcribe|spoken word", "转录|录音里的话"},
	{"music", "music|song|instrumental|backing track|melody|lyria", "背景曲|配乐|作曲|歌曲|纯音乐|音乐"},
	{"speech", "speech|aloud|voice|text to speech|speak", "语音合成|朗读|有声"},
	{"video", "video|veo|moving clip|clip", "视频|短片"},
	{"image", "image|picture|illustration|photograph|photo|poster|imagen", "海报|图片|照片|画一张|图像"},
	{"comment", "comment", "评论"},
	{"thread", "thread|reply|replie", "讨论串|回复"},
	{"pull_request", "pull request|pull|pr", "拉取请求|合并请求"},
	{"workflow", "workflow|github action", "工作流|运行列表"},
	{"commit", "commit|sha", "提交历史|指定提交"},
	{"branch", "branch|branche", "分支"},
	{"code", "source code|source file|implementation|symbol|function|code", "源码|源代码|函数"},
	{"issue", "issue|bug report|bug ticket|ticket", "工单|缺陷|问题"},
	{"tasklist", "task list|tasklist|todo list|to do list", "任务清单|待办清单"},
	{"task", "task|to do|todo", "待办|任务"},
	{"database", "data source|database|row", "数据源|数据库|数据行"},
	{"page", "page|content block|block", "页面|内容块"},
	{"permission", "permission|role|reader access|who can access|who access|grant access", "权限|访问权限|谁能访问"},
	{"event", "meeting|calendar event|calendar|event", "会议|日历事件|日历"},
	{"document", "document|google doc|docx", "云文档|文档"},
	{"message", "message|chat notification|reminder|conversation history", "提醒|聊天消息|消息"},
	{"channel", "channel|conversation", "频道"},
	{"file", "file|readme", "文件"},
	{"text", "text response|prose|answer|draft|saved response|email draft|answer text|response|text", "一段回答|文字|邮件草稿|介绍文字"},
	{"model", "model|model identifier", "模型"},
	{"repository", "repo|repository", "仓库"},
}

var apiSearchForms = map[string]string{
	"issue": "issue bug ticket", "pull_request": "pull request PR", "code": "source code symbol",
	"repository": "repository repo", "video": "video clip render", "image": "image picture poster",
	"music": "music song instrumental", "text": "text response", "speech": "speech audio voice",
	"transcript": "audio transcription transcript", "task": "task todo", "tasklist": "task list",
	"database": "database data source rows", "document": "document doc",
	"permission": "permission access", "event": "calendar event", "thread": "thread replies",
	"workflow": "workflow actions", "comment": "comment", "token": "token count",
}

var apiActions = []apiPhrases{
	{"transcribe", "transcribe|transcribed|transcription|spoken word", "转录|语音转文字"},
	{"embed", "embed|embedding|numeric vector", "向量"},
	{"count", "count|calculate|estimate|token count", "统计|计数"},
	{"status", "progress|finished already|status|statu|operation id|operation name", "进度|状态"},
	{"download", "download|downloadable|file url|completed output", "下载|成品地址"},
	{"delete", "delete|remove", "删除|移除"},
	{"merge", "merge", "合并请求|合并分支"},
	{"run", "dispatch|trigger|run", "触发|立即运行"},
	{"grant", "grant|give access|reader access", "授予|共享给"},
	{"upload", "upload", "上传"},
	{"export", "export", "导出"},
	{"append", "append|add block", "追加"},
	{"update", "update|edit|modify|change|close existing", "更新|修改|编辑|换掉"},
	{"send", "send|post", "发送|发一条|发到"},
	{"create", "create|open new|open bug|open issue|opening|add|leave comment|schedule", "新建|创建|添加|安排新"},
	{"generate", "generate|generation|genrate|make|compose|synthesize|turn|write|draft|speak|submit", "生成|谱一首|画一张|做成|写一段|朗读|配乐"},
	{"query", "query|filter", "筛选|查询数据行"},
	{"search", "search|locate|find|matching|look up", "查找|搜索|检索"},
	{"list", "list|enumerate|show|history|all|review", "列出|列表|安排|历史"},
	{"get", "retrieve|fetch|read|get|view|detail|extract|inspect", "读取|获取|查看|查询|详情"},
}

var apiGenericSearchWord = wordSet("get retrieving retrieve fetch read show view list enumerate all search find matching lookup look up locate query update edit modify change close create add new insert delete remove generate generation render compose submit synthesize speak make run count calculate estimate check status progress download completed finished output result upload export send post grant append merge history detail already using existing identifier number id one single record api http method endpoint request operation target action path object type resource tool")
var apiModifiers = wordSet("template preset policy rule layout ledger manifest archive cache license budget audit asset setting configuration checkpoint report")

var apiNegation = regexp.MustCompile(`(?i)\b(?:without|do not|don't|never|before)\b|不要|不得|无需|不修改|不删除`)
var apiSequence = regexp.MustCompile(`(?i)\bthen\b|并且|并在|然后`)
var apiSingular = regexp.MustCompile(`\b(?:one|single|by id|by number|number [0-9]+|using its id|this sha|known issue|at a path)\b|用 guid|详情|按路径|纯文本内容`)
var apiCompoundGet = regexp.MustCompile(`\b(?:read|show|check|retrieve|fetch|get|view|find|locate)\b`)

func apiRouteMetadata(cap Capability) (method, path string) {
	if annotations, ok := cap.Annotations.(map[string]any); ok {
		method, _ = annotations["method"].(string)
		path, _ = annotations["path"].(string)
	}
	return strings.ToUpper(method), path
}

type apiText struct {
	words  []string
	padded string
	raw    string
}

func newAPIText(value string) apiText {
	value = value[:min(len(value), 8192)]
	words := searchTokens(value)
	return apiText{words: words, padded: " " + strings.Join(words, " ") + " ", raw: strings.ToLower(value)}
}

func (text apiText) has(words string) bool {
	return strings.Contains(text.padded, " "+words+" ")
}

func (text apiText) matches(phrase apiPhrases) bool {
	for word := range strings.SplitSeq(phrase.english, "|") {
		if word != "" && text.has(word) {
			return true
		}
	}
	for pattern := range strings.SplitSeq(phrase.han, "|") {
		if pattern != "" && strings.Contains(text.raw, pattern) {
			return true
		}
	}
	return false
}

func (text apiText) first(rules []apiPhrases) string {
	for _, rule := range rules {
		if text.matches(rule) {
			return rule.label
		}
	}
	return ""
}

func (text apiText) resource() string {
	resource := text.first(apiResources)
	if resource == "" {
		return ""
	}
	for i, word := range text.words {
		if i > 0 && apiModifiers[word] && (text.words[i-1] == resource || text.has(strings.ReplaceAll(resource, "_", " ")+" "+word)) {
			return resource + "_" + word
		}
	}
	return resource
}

func (text apiText) providerKey() string {
	// A qualified product name is more specific than a company name. A bare
	// resource word still allows an explicitly named provider to rank first.
	if product := text.first(apiProviderProducts); product != "" {
		return product
	}
	return text.first(apiProviders)
}

func generativeAPIResource(resource string) bool {
	switch resource {
	case "video", "image", "music", "text", "speech":
		return true
	}
	return false
}

func readAPIAction(action string) bool {
	switch action {
	case "get", "list", "search", "status", "query", "download", "count", "export":
		return true
	}
	return false
}

func adjustAPIIntent(intent apiIntent) apiIntent {
	switch intent.resource {
	case "channel":
		if intent.action == "send" || intent.action == "delete" || intent.action == "update" {
			intent.resource = "message"
		}
	case "image":
		if intent.action == "update" {
			intent.action = "edit"
		}
	case "database":
		if intent.action == "list" || intent.action == "get" {
			intent.action = "query"
		}
	}
	if generativeAPIResource(intent.resource) && intent.action == "create" {
		intent.action = "generate"
	}
	return intent
}

func apiDocumentIntent(providerKey, op, path, method, description, inputs, output string) apiIntent {
	name := newAPIText(op)
	resource := name.resource()
	action := name.first(apiActions)
	// Names can contain secondary operations. Their leading verb is stronger
	// evidence, except for explicit media result/status and protocol actions.
	if len(name.words) > 0 {
		leading := newAPIText(name.words[0]).first(apiActions)
		if leading != "" && (action == "" || action == "merge" || action == "create" || action == "run") {
			action = leading
		}
	}
	if resource == "" || resource == "model" {
		for route := range strings.SplitSeq(path, "/") {
			if route == "" || strings.HasPrefix(route, "{") {
				continue
			}
			if candidate := newAPIText(route).resource(); candidate != "" {
				resource = candidate
			}
		}
	}
	var summary apiText
	if resource == "" || action == "" || resource == "model" || resource == "channel" || action == "get" || action == "run" {
		summary = newAPIText(description)
	}
	if resource == "" || resource == "model" {
		if candidate := newAPIText(output).resource(); candidate != "" {
			resource = candidate
		} else if candidate := summary.resource(); candidate != "" {
			resource = candidate
		} else if resource == "" {
			resource = newAPIText(inputs).resource()
		}
	}
	if action == "" {
		action = summary.first(apiActions)
	}
	if name.has("query") {
		action = "query"
	}
	if name.has("add block") {
		action = "append"
	}
	if name.has("get thread") || name.has("read history") {
		action = "list"
	}
	if name.has("read history") && (summary.has("message") || providerKey == "slack") {
		resource = "message"
	}
	if name.has("list conversation") {
		resource = "channel"
	}
	if generativeAPIResource(resource) {
		switch {
		case name.has("operation") && (action == "get" || method == "GET"), name.has("status"):
			action = "status"
		case name.has("result") && (action == "get" || method == "GET"):
			action = "download"
		}
	}
	if action == "" || action == "get" && method == "GET" {
		switch method {
		case "GET", "HEAD":
			action = "get"
			if actionFound := summary.first(apiActions); readAPIAction(actionFound) {
				action = actionFound
			}
			if action == "get" && strings.HasSuffix(path, "/status") {
				action = "status"
			}
		case "PATCH", "PUT":
			action = "update"
		case "DELETE":
			action = "delete"
		}
	}
	return adjustAPIIntent(apiIntent{provider: providerKey, resource: resource, action: action})
}

func (index *APISearchIndex) queryIntents(query string) []apiIntent {
	parts := apiSequence.Split(query, 2)
	if len(parts) == 1 {
		return []apiIntent{index.queryIntent(query)}
	}
	first, second := index.queryIntent(parts[0]), index.queryIntent(parts[1])
	if first.action == "" || second.action == "" {
		return []apiIntent{index.queryIntent(query)}
	}
	if second.provider == "" {
		second.provider = first.provider
	}
	if second.resource == "" {
		second.resource = first.resource
	}
	return []apiIntent{first, second}
}

func (index *APISearchIndex) queryIntent(query string) apiIntent {
	if cut := apiNegation.FindStringIndex(query); cut != nil && cut[0] > 0 {
		query = query[:cut[0]]
	}
	text := newAPIText(query)
	for i, word := range text.words[:min(len(text.words), apiTermLimit)] {
		if corrected := index.correctWord(word); corrected != word {
			text.words[i] = corrected
		}
	}
	text.padded = " " + strings.Join(text.words, " ") + " "
	provider := text.providerKey()
	if provider == "" {
		for _, word := range text.words {
			if len(index.providers[word]) > 0 {
				provider = word
				break
			}
		}
	}
	action := text.first(apiActions)
	resource := text.resource()
	if requestedEffect(text.raw) == effectRead && action != "" && !readAPIAction(action) {
		// In "show open tickets", open describes the tickets. It does not
		// ask the tool to create one. The same rule covers read-only Chinese.
		for _, rule := range apiActions {
			if readAPIAction(rule.label) && text.matches(rule) {
				action = rule.label
				break
			}
		}
	}
	if resource == "model" && action == "generate" {
		resource = "text"
	}
	if generativeAPIResource(resource) && action == "generate" && (text.has("job") || text.has("operation")) && apiCompoundGet.MatchString(text.raw) {
		action = "status"
	}
	if resource == "message" && (text.has("channel") || text.has("conversation")) && (action == "get" || action == "list") {
		action = "list"
	}
	if resource == "event" && (action == "get" || action == "list") && (text.has("meeting") || strings.Contains(text.raw, "安排")) && !apiSingular.MatchString(text.raw) {
		action = "list"
	}
	if resource == "thread" && action == "get" {
		action = "list"
	}
	if resource == "issue" && action == "get" && (strings.Contains(text.raw, "issues") || strings.Contains(text.raw, "tickets")) && !apiSingular.MatchString(text.raw) {
		action = "list"
	}
	if action == "query" && (resource != "database" && resource != "") && (text.has("list") || text.has("matching")) {
		action = "list"
	}
	if (action == "" || action == "search" || action == "get" || action == "list") && apiSingular.MatchString(text.raw) {
		action = "get"
	}
	intent := apiIntent{provider: provider, resource: resource, action: action}
	for i, word := range text.words {
		if !apiGenericSearchWord[word] && !slices.Contains(text.words[:i], word) {
			intent.subjectWords++
			if intent.subjectWords == 3 {
				break
			}
		}
	}
	if len(text.words) == 1 && action != "" {
		// A bare action is a valid browse query. In a longer request it
		// must be supported by the resource, provider, or lexical evidence.
		word := "|" + text.words[0] + "|"
		intent.actionOnly = slices.ContainsFunc(apiActions, func(rule apiPhrases) bool {
			return rule.label == action && (strings.Contains("|"+rule.english+"|", word) || strings.Contains("|"+rule.han+"|", word))
		})
	}
	return adjustAPIIntent(intent)
}

func apiProfileScore(doc apiSearchDoc, target apiIntent, lexical float64, evidence apiEvidence) (float64, bool) {
	actual := doc.intent
	resourceMatch := target.resource != "" && target.resource == actual.resource
	providerMatch := target.provider != "" && target.provider == actual.provider
	actionMatch := target.action != "" && target.action == actual.action
	// Requiring some subject evidence avoids turning a shared action word into
	// an unrelated tool suggestion. Strong lexical evidence can compensate for
	// an unknown or mismatched inferred label.
	if !resourceMatch && !providerMatch {
		if evidence.weight == 0 && !(target.actionOnly && actionMatch) {
			return 0, false
		}
		if target.subjectWords >= 3 && evidence.direct < 2 && !evidence.identity {
			return 0, false
		}
	}
	if target.resource != "" && !resourceMatch && evidence.weight < 1.1 {
		return 0, false
	}
	if target.provider != "" && len(actual.provider) > 0 && !providerMatch && !resourceMatch && evidence.weight < 2 {
		return 0, false
	}
	score := .75 * lexical
	if target.provider != "" {
		if providerMatch {
			score += 2.4
		} else if actual.provider != "" {
			score -= 1.8
		}
	}
	if target.resource != "" {
		if resourceMatch {
			score += 2.8
		} else if actual.resource != "" {
			score -= .75
		}
	}
	if target.action != "" {
		if actionMatch {
			score += 2.2
		} else if actual.action != "" {
			score -= .65
		}
		if readAPIAction(target.action) && ((!readAPIAction(actual.action) && actual.action != "") || doc.effect == effectWrite && !readAPIAction(actual.action)) {
			score -= 1.4
		}
	}
	return score, true
}
