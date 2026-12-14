// 好奇心上网学习器：程序自己在中文维基百科上，顺着好奇心一篇一篇读文章。
// 运行方法：在这个文件夹里执行 go run .  然后用浏览器打开 http://localhost:8090
//
// 好奇心规则（叫“信息缺口”）：
//
//	一个概念在已经读过的文章里被提到的次数越多，而自己还没读过它，就越想去读。
//	离起点话题越远的概念，吸引力打折扣（每远一层 × 0.7），这样它不会跑题太远。
//
// 惊讶度：读完一篇文章，里面的概念有多少是第一次见到的。
package main // main 包编译后是可以直接运行的程序

import (
	"encoding/json" // 在 Go 数据和 JSON 文本之间互相转换
	"fmt"           // 格式化文字
	"html"          // 把 &amp; 这类 HTML 转义字符还原成普通文字
	"log"           // 打印日志；log.Fatal 打印后结束程序
	"math"          // 数学函数，这里用 math.Pow 算乘方
	"net/http"      // HTTP 服务器（给浏览器提供网页）和 HTTP 客户端（去访问维基百科）
	"net/url"       // 拼网址参数
	"regexp"        // 正则表达式
	"sort"          // 排序
	"strconv"       // 字符串和数字互相转换
	"strings"       // 字符串处理
	"sync"          // 锁
	"time"          // 时间和等待
	"unicode/utf8"  // 按“字”数字符串长度
)

// const ( ... ) 一次声明多个常量。
const (
	port       = ":8090"                              // 网页服务的端口
	maxPages   = 30                                   // 安全上限：一次最多读 30 篇
	pageDelay  = 3 * time.Second                      // 每读完一篇，等 3 秒再读下一篇，避免给维基百科造成压力
	depthDecay = 0.7                                  // 每离起点远一层，好奇分乘以 0.7
	apiURL     = "https://zh.wikipedia.org/w/api.php" // 只访问这一个网址
)

// Card 是一篇读完的文章留下的学习记录。
// 字段后面反引号里的 `json:"title"` 叫“结构体标签”：转成 JSON 时，这个字段的名字写成 title。
type Card struct {
	Title       string `json:"title"`       // 文章标题
	Summary     string `json:"summary"`     // 文章开头的一段话
	Depth       int    `json:"depth"`       // 离起点隔了几层
	From        string `json:"from"`        // 是在哪篇文章里第一次看到它的
	Reason      string `json:"reason"`      // 为什么选它
	Links       int    `json:"links"`       // 这篇文章开头提到了多少个概念
	NewConcepts int    `json:"newConcepts"` // 其中第一次见到的有多少个
	Surprise    int    `json:"surprise"`    // 惊讶度，百分比
}

// Candidate 是“好奇清单”里的一项：一个还没读、但想读的概念。
type Candidate struct {
	Title    string  `json:"title"`
	Mentions int     `json:"mentions"` // 被已读文章提到了几次
	Depth    int     `json:"depth"`
	From     string  `json:"from"`
	Score    float64 `json:"score"` // 好奇分
}

// State 是发给网页界面的全部数据。
type State struct {
	Running    bool        `json:"running"`
	Status     string      `json:"status"`
	Phase      string      `json:"phase"`   // 状态代号，界面上的小人根据它做动作
	Current    string      `json:"current"` // 正在读或刚读完的标题
	Topic      string      `json:"topic"`
	Cards      []Card      `json:"cards"`
	Candidates []Candidate `json:"candidates"`
	Known      int         `json:"known"` // 一共见过多少个概念
	MaxPages   int         `json:"maxPages"`
}

// Learner 是学习器本身，保存它学到的一切。
type Learner struct {
	mu       sync.Mutex        // 锁：同一时间只允许一处代码读写下面这些字段
	running  bool              // 是否正在学习
	stopFlag bool              // 用户是否点了“停止”
	status   string            // 当前状态说明
	phase    string            // 状态代号：idle 等待 / thinking 准备 / reading 在读 / learned 读完 / confused 跳过 / sleeping 被限速 / done 结束
	current  string            // 正在读或刚读完的标题
	topic    string            // 起点话题
	cards    []Card            // 学习记录
	mentions map[string]int    // 每个概念被已读文章提到了几次
	depth    map[string]int    // 每个概念离起点隔了几层
	from     map[string]string // 每个概念第一次是在哪篇文章里看到的
	read     map[string]bool   // 已经读过（或试着读过）的标题
}

// dateTitle 匹配纯数字或日期类标题，例如“2023”“1998年”“3月5日”“20世纪”。
// regexp.MustCompile 把正则表达式文字编译好；写错了会在程序启动时直接报错。
// 反引号 `...` 是“原样字符串”，里面的 \ 不需要转义。
var dateTitle = regexp.MustCompile(`^[0-9]+$|[0-9]+(年|月|日|世纪|年代)`)

// skipTitle 判断一个概念要不要忽略。日期类页面到处都被提到，但读了学不到什么。
func skipTitle(t string) bool {
	return dateTitle.MatchString(t) // MatchString 返回 true 表示匹配上了
}

// setStatus 加锁后修改状态代号和状态文字。
// (l *Learner) 写在 func 和函数名之间，表示这是 Learner 类型的“方法”，调用时写 l.setStatus(...)。
// * 表示 l 是指针，方法里修改 l 的字段，改的就是外面那一个 Learner。
func (l *Learner) setStatus(phase, s string) { // phase, s string：两个参数类型相同时，可以只在最后写一次类型
	l.mu.Lock()         // 加锁
	defer l.mu.Unlock() // defer：这个函数结束时（不管从哪里 return）自动执行解锁
	l.phase = phase
	l.status = s
}

// stopped 加锁后读取“是否点了停止”。
func (l *Learner) stopped() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stopFlag
}

// wait 等待 d 这么长时间，每秒检查一次是否点了停止。点了停止就提前返回 false。
func (l *Learner) wait(d time.Duration) bool { // time.Duration 是表示“一段时间”的类型
	for d > 0 {
		if l.stopped() {
			return false
		}
		step := min(d, time.Second) // min 返回两个值里较小的那个
		time.Sleep(step)            // 程序在这里暂停 step 这么长时间
		d -= step                   // d -= step 等于 d = d - step
	}
	return !l.stopped()
}

// start 开始一次新的学习。返回 false 表示已经在学习中，不能重复开始。
func (l *Learner) start(topic string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.running {
		return false
	}
	l.running = true
	l.stopFlag = false
	l.topic = topic
	l.cards = nil                         // nil 表示空，清空学习记录
	l.mentions = map[string]int{topic: 1} // 创建 map 并放入第一项：键 topic，值 1
	l.depth = map[string]int{topic: 0}    // 起点在第 0 层
	l.from = map[string]string{topic: ""} // 起点没有来源
	l.read = map[string]bool{}            // 空 map
	l.status = "准备开始"
	l.phase = "thinking"
	l.current = ""
	go l.run() // go 关键字：让 l.run() 在后台单独运行（这叫 goroutine），start 不用等它结束就返回
	return true
}

// stop 请求停止。学习循环会在一秒内发现这个标记。
func (l *Learner) stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.stopFlag = true
	if l.running {
		l.status = "正在停止……"
	}
}

// candidates 算出还没读的概念里，好奇分最高的前 n 个。调用前必须已经加锁。
func (l *Learner) candidates(n int) []Candidate {
	var list []Candidate
	for title, count := range l.mentions { // range 遍历 map：每次得到一个键 title 和它的值 count
		if l.read[title] || skipTitle(title) { // 读过的、日期类的，跳过
			continue // continue：跳过这一项，直接进入下一轮循环
		}
		d := l.depth[title]
		score := float64(count) * math.Pow(depthDecay, float64(d)) // float64(...) 把整数转成小数；math.Pow(a, b) 是 a 的 b 次方
		list = append(list, Candidate{Title: title, Mentions: count, Depth: d, From: l.from[title], Score: score})
	}
	// sort.Slice 按给定规则排序。第二个参数是一个“匿名函数”：func(i, j int) bool { ... }，
	// 它回答“第 i 个是否应该排在第 j 个前面”。
	sort.Slice(list, func(i, j int) bool {
		if list[i].Score != list[j].Score {
			return list[i].Score > list[j].Score // 好奇分高的在前
		}
		return list[i].Title < list[j].Title // 分数一样就按标题排，保证每次顺序一致
	})
	if len(list) > n {
		list = list[:n] // list[:n] 取切片的前 n 个元素
	}
	return list
}

// run 是学习循环，在后台 goroutine 里运行。
func (l *Learner) run() {
	defer l.finish() // 不管从哪里结束，最后都执行 finish

	// 最多尝试 maxPages*2 次（有些会是消歧义页或读取失败），读满 maxPages 篇就停。
	for attempt := 0; attempt < maxPages*2; attempt++ {
		// ① 定目标：从好奇清单里挑分数最高的
		l.mu.Lock()
		if l.stopFlag {
			l.status = "已停止"
			l.phase = "done"
			l.mu.Unlock()
			return
		}
		if len(l.cards) >= maxPages {
			l.status = fmt.Sprintf("已读满 %d 篇（安全上限），自动停止", maxPages) // Sprintf 按格式拼文字，返回字符串
			l.phase = "done"
			l.mu.Unlock()
			return
		}
		top := l.candidates(1)
		if len(top) == 0 {
			l.status = "好奇清单空了，没有可以读的"
			l.phase = "done"
			l.mu.Unlock()
			return
		}
		next := top[0]
		l.read[next.Title] = true
		l.status = fmt.Sprintf("正在读第 %d 篇：%s", len(l.cards)+1, next.Title)
		l.phase = "reading"
		l.current = next.Title
		l.mu.Unlock() // 上网可能要好几秒，上网期间不拿着锁，界面才能随时读取状态

		// ② 去尝试：上网读这篇文章
		page, err := l.fetchPage(next.Title)
		switch { // switch 后面不写变量时，从上到下找第一个为 true 的 case
		case err != nil: // err 不是 nil，说明出错了
			l.setStatus("confused", "读取失败，跳过："+next.Title+"（"+err.Error()+"）") // err.Error() 取出错误的文字说明
			log.Printf("读取失败：%s：%v", next.Title, err)                          // %v 按默认格式打印任何值
		case page.Disambig:
			l.mu.Lock()
			l.read[page.Title] = true
			l.status = "《" + page.Title + "》是消歧义页（只列出同名的不同意思），跳过"
			l.phase = "confused"
			l.current = page.Title
			l.mu.Unlock()
		default:
			// ③ 看结果、更新自己
			l.mu.Lock()
			c := l.learn(next, page)
			l.status = fmt.Sprintf("读完《%s》，惊讶度 %d%%，稍等一下读下一篇", c.Title, c.Surprise) // %% 打印一个百分号
			l.phase = "learned"
			l.current = c.Title
			l.mu.Unlock()
		}

		if !l.wait(pageDelay) {
			l.setStatus("done", "已停止")
			return
		}
	}
	l.setStatus("done", "尝试次数用完，自动停止")
}

// finish 把“正在学习”标记改回 false。
func (l *Learner) finish() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.running = false
}

// learn 把一篇读完的文章记进知识库，算出惊讶度，返回这篇的学习记录。调用前必须已经加锁。
func (l *Learner) learn(c Candidate, page Page) Card {
	l.read[page.Title] = true // 维基百科可能把标题跳转到正式名称，正式名称也标记为读过

	total, fresh := 0, 0 // 一行声明两个变量，都从 0 开始
	for _, t := range page.Links {
		if skipTitle(t) {
			continue
		}
		total++
		if _, seen := l.mentions[t]; !seen { // 只关心“这个键在不在”，值用 _ 丢掉
			fresh++                  // 第一次见到这个概念
			l.depth[t] = c.Depth + 1 // 它比当前文章再远一层
			l.from[t] = page.Title   // 记下是在哪看到的
		}
		l.mentions[t]++ // 提到次数加 1；键不存在时，取出的是 0，加 1 后存进去
	}

	// 正文里提到了哪些“见过但还没读”的概念（包括刚加进来的），每个再加 1 次提到。
	// 这样，真正在文字里被讨论的概念，分数会比只在链接列表里出现的更高。
	for t := range l.mentions { // range 遍历 map 时只写一个变量，就只取键
		if !l.read[t] && strings.Contains(page.Text, t) { // strings.Contains 判断前者是否包含后者
			l.mentions[t]++
		}
	}

	surprise := 0
	if total > 0 {
		surprise = fresh * 100 / total // 整数除法，结果直接舍掉小数
	}

	reason := "起点话题"
	if c.Depth > 0 {
		reason = fmt.Sprintf("被提到 %d 次但还没读过，好奇分 %.2f", c.Mentions, c.Score) // %.2f 表示保留两位小数
	}

	card := Card{
		Title: page.Title, Summary: shorten(page.Text, 160), Depth: c.Depth, From: c.From,
		Reason: reason, Links: total, NewConcepts: fresh, Surprise: surprise,
	}
	l.cards = append(l.cards, card)
	return card
}

// Page 是从维基百科读回来的一篇文章。
type Page struct {
	Title    string
	Text     string   // 开头部分的正文
	Links    []string // 开头部分链接到的概念
	Disambig bool     // 是否是消歧义页
}

// wikiLink 和 parseResp 描述维基百科返回的 JSON 长什么样，json.Decode 会按标签把数据填进去。
type wikiLink struct {
	NS     int    `json:"ns"` // 命名空间，0 表示普通文章（不是讨论页、模板等）
	Title  string `json:"title"`
	Exists bool   `json:"exists"` // 这个页面是否真的存在
}

type parseResp struct {
	Parse struct { // 字段的类型可以直接写一个 struct，不用另外起名字
		Title      string            `json:"title"`
		Text       string            `json:"text"`       // 开头部分的 HTML
		Links      []wikiLink        `json:"links"`      // 开头部分的链接
		Properties map[string]string `json:"properties"` // 页面属性，消歧义页里有 disambiguation 这一项
	} `json:"parse"`
	Error *struct { // * 表示指针；维基百科没返回 error 时，它就是 nil
		Code string `json:"code"` // 错误代号，missingtitle 表示没有这个标题的文章
		Info string `json:"info"`
	} `json:"error"`
}

// searchResp 是搜索接口返回的 JSON。
type searchResp struct {
	Query struct {
		Search []struct {
			Title string `json:"title"`
		} `json:"search"`
	} `json:"query"`
}

// searchTitle 搜索和 keyword 相关的文章，在前 5 个结果里挑标题最短的（通常是更基本的概念）。
// 一个都没搜到时返回空字符串 ""。
func (l *Learner) searchTitle(keyword string) (string, error) {
	var r searchResp
	err := l.getJSON(url.Values{
		"action":   {"query"},
		"list":     {"search"},
		"srsearch": {keyword},
		"srlimit":  {"5"},
		"srprop":   {""}, // 不需要摘要等额外信息
	}, &r)
	if err != nil {
		return "", err
	}
	best := ""
	for _, item := range r.Query.Search {
		// utf8.RuneCountInString 数一个字符串里有几个字（汉字算一个）
		if best == "" || utf8.RuneCountInString(item.Title) < utf8.RuneCountInString(best) {
			best = item.Title
		}
	}
	return best, nil
}

// client 是访问维基百科用的 HTTP 客户端。&http.Client{...} 创建一个 Client 并取得它的地址（指针）。
// Timeout 设为 15 秒：一次请求超过 15 秒没完成就放弃。
var client = &http.Client{Timeout: 15 * time.Second}

// getJSON 向维基百科发请求，把返回的 JSON 解析进 out。
// 被限速（状态码 429）时，按网站给的时间等待后重试，最多重试 3 次。
// out any：any 表示“任何类型都可以”，这里传进来的是响应结构体的指针。
func (l *Learner) getJSON(params url.Values, out any) error { // url.Values 是网址参数的集合；error 是 Go 表示“错误”的类型
	params.Set("format", "json")
	params.Set("formatversion", "2")
	fullURL := apiURL + "?" + params.Encode() // Encode 把参数拼成 a=1&b=2，并处理中文编码

	for try := 0; ; try++ { // 条件不写，表示一直循环，靠里面的 return 结束
		req, err := http.NewRequest("GET", fullURL, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "curious-reader-demo/0.1 (local learning experiment)") // 维基百科要求说明是什么程序在访问
		resp, err := client.Do(req)                                                         // 真正发出请求
		if err != nil {
			return err
		}

		if resp.StatusCode == http.StatusTooManyRequests && try < 3 { // 429：请求太频繁，被限速
			resp.Body.Close()                                        // 这次的响应不用了，先关掉
			sec, err := strconv.Atoi(resp.Header.Get("Retry-After")) // 网站在 Retry-After 里告诉我们要等几秒；Atoi 把文字转成整数
			if err != nil || sec <= 0 || sec > 120 {
				sec = 20 // 没给、给错或给得太长，就等 20 秒
			}
			l.setStatus("sleeping", fmt.Sprintf("被维基百科限速了，按要求等待 %d 秒后重试", sec))
			if !l.wait(time.Duration(sec) * time.Second) { // time.Duration(sec) 把整数转成时间类型，再乘以 1 秒
				return fmt.Errorf("已停止") // fmt.Errorf 创建一个带文字说明的错误
			}
			l.setStatus("reading", "限速结束，继续读……")
			continue // 回到循环开头，重新请求
		}

		// 匿名函数立即执行：func() error { ... }() ，这样里面的 defer 在这个小函数结束时就关闭响应。
		return func() error {
			defer resp.Body.Close() // 关闭响应，释放网络连接
			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("维基百科返回状态 %d", resp.StatusCode)
			}
			return json.NewDecoder(resp.Body).Decode(out) // 把响应内容按 JSON 解析，填进 out 指向的结构体
		}()
	}
}

// 下面几个正则表达式用来把 HTML 变成纯文字。(?s) 表示 . 也能匹配换行。
var (
	paraRe = regexp.MustCompile(`(?s)<p>(.*?)</p>`)                            // 找出每个段落
	refRe  = regexp.MustCompile(`(?s)<sup[^>]*class="[^"]*reference.*?</sup>`) // 找出参考文献角标，例如 [1]
	tagRe  = regexp.MustCompile(`<[^>]+>`)                                     // 找出所有 HTML 标签
)

// fetchPage 读一篇文章开头那一节：链接、正文、是否消歧义页。一次请求全部拿到。
func (l *Learner) fetchPage(title string) (Page, error) {
	var p parseResp
	err := l.getJSON(url.Values{ // url.Values{键: {值}} 直接写出参数；每个值是一个字符串切片
		"action":     {"parse"},
		"page":       {title},
		"section":    {"0"},                     // 只要开头那一节
		"prop":       {"links|properties|text"}, // 要链接、页面属性、正文
		"variant":    {"zh-cn"},                 // 转成简体
		"disabletoc": {"1"},                     // 不要目录
		"redirects":  {"1"},                     // 自动跟随跳转
	}, &p) // &p 取 p 的地址，getJSON 才能把数据填进 p
	if err != nil {
		return Page{}, err // Page{} 是一个所有字段都为空的 Page
	}
	if p.Error != nil {
		if p.Error.Code == "missingtitle" { // 没有这个标题的文章：搜索一篇最相关的来读
			found, err := l.searchTitle(title)
			if err != nil {
				return Page{}, err
			}
			if found == "" || found == title {
				return Page{}, fmt.Errorf("维基百科上找不到和“%s”相关的文章", title)
			}
			l.setStatus("reading", fmt.Sprintf("没有《%s》这篇文章，改读最相关的《%s》", title, found))
			return l.fetchPage(found) // 函数调用自己，用找到的标题再读一次
		}
		return Page{}, fmt.Errorf("%s", p.Error.Info)
	}

	page := Page{Title: p.Parse.Title}
	_, page.Disambig = p.Parse.Properties["disambiguation"] // 有这个键就是消歧义页

	for _, link := range p.Parse.Links {
		if link.NS == 0 && link.Exists && link.Title != page.Title { // && 表示“并且”
			page.Links = append(page.Links, link.Title)
		}
	}

	var parts []string
	for _, m := range paraRe.FindAllStringSubmatch(p.Parse.Text, -1) { // 找出所有段落；-1 表示不限数量；m[1] 是括号里匹配到的内容
		s := refRe.ReplaceAllString(m[1], "") // 删掉参考文献角标
		s = tagRe.ReplaceAllString(s, "")     // 删掉 HTML 标签
		s = strings.TrimSpace(html.UnescapeString(s))
		if s != "" {
			parts = append(parts, s)
		}
	}
	page.Text = strings.Join(parts, " ") // 用空格把各段连起来
	return page, nil                     // nil 表示没有错误
}

// shorten 把文字截到最多 n 个字。
func shorten(s string, n int) string {
	r := []rune(s) // []rune 把字符串按“字”拆开；直接按下标截取会把一个汉字截成半个
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "……"
}

// main 是程序入口。
func main() {
	l := &Learner{status: "等待开始", phase: "idle"} // 创建学习器，取得它的指针

	// http.Handle 注册“访问某个路径时由谁处理”。
	// "GET /" 表示所有 GET 请求（下面没单独注册的），交给 FileServer：直接把 static 文件夹里的文件发给浏览器。
	http.Handle("GET /", http.FileServer(http.Dir("static")))

	// http.HandleFunc 注册一个处理函数。func(w, r) 是匿名函数：
	// w 用来写回给浏览器的内容，r 是浏览器发来的请求。
	http.HandleFunc("POST /api/start", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Topic string `json:"topic"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Topic) == "" {
			http.Error(w, "请输入一个话题", http.StatusBadRequest) // 返回 400 错误和一段说明
			return
		}
		if !l.start(strings.TrimSpace(body.Topic)) {
			http.Error(w, "已经在学习中，请先停止", http.StatusConflict) // 返回 409
			return
		}
		w.WriteHeader(http.StatusNoContent) // 返回 204：成功，没有内容
	})

	http.HandleFunc("POST /api/stop", func(w http.ResponseWriter, r *http.Request) {
		l.stop()
		w.WriteHeader(http.StatusNoContent)
	})

	// 网页每秒来要一次最新状态。
	http.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		defer l.mu.Unlock()
		s := State{
			Running: l.running, Status: l.status, Phase: l.phase, Current: l.current, Topic: l.topic, Cards: l.cards,
			Candidates: l.candidates(10), Known: len(l.mentions), MaxPages: maxPages, // len 用在 nil 的 map 上结果是 0
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(s) // 把 s 转成 JSON 写给浏览器
	})

	log.Printf("已启动，用浏览器打开 http://localhost%s", port)
	log.Fatal(http.ListenAndServe(port, nil)) // 开始监听端口；正常情况下这一行会一直运行，出错才返回
}
