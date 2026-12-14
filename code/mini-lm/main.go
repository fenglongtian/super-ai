// 迷你语言模型：读 19 首五言唐诗，学“看到一个字，猜下一个字”。
// 原理和大语言模型的预训练相同：猜错了多少，就把参数往正确答案调多少。
// 区别只在规模：这里只有几百个字、几万个参数；大模型是几万亿个字、几千亿个参数。
//
// 运行方法：在这个文件夹里执行 go run .
package main // main 包编译后是可以直接运行的程序

import ( // 导入要用的标准库
	"fmt"       // 打印文字
	"math"      // 数学函数：math.Exp 是 e 的乘方
	"math/rand" // 随机数
	"sort"      // 排序
	"strings"   // 字符串处理
)

// corpus 是训练材料：19 首五言唐诗。[]string{...} 是字符串切片，每个元素是一首诗。
var corpus = []string{
	"床前明月光，疑是地上霜。举头望明月，低头思故乡。",                         // 李白《静夜思》
	"春眠不觉晓，处处闻啼鸟。夜来风雨声，花落知多少。",                         // 孟浩然《春晓》
	"白日依山尽，黄河入海流。欲穷千里目，更上一层楼。",                         // 王之涣《登鹳雀楼》
	"红豆生南国，春来发几枝。愿君多采撷，此物最相思。",                         // 王维《相思》
	"空山不见人，但闻人语响。返景入深林，复照青苔上。",                         // 王维《鹿柴》
	"千山鸟飞绝，万径人踪灭。孤舟蓑笠翁，独钓寒江雪。",                         // 柳宗元《江雪》
	"锄禾日当午，汗滴禾下土。谁知盘中餐，粒粒皆辛苦。",                         // 李绅《悯农》其二
	"春种一粒粟，秋收万颗子。四海无闲田，农夫犹饿死。",                         // 李绅《悯农》其一
	"松下问童子，言师采药去。只在此山中，云深不知处。",                         // 贾岛《寻隐者不遇》
	"独坐幽篁里，弹琴复长啸。深林人不知，明月来相照。",                         // 王维《竹里馆》
	"人闲桂花落，夜静春山空。月出惊山鸟，时鸣春涧中。",                         // 王维《鸟鸣涧》
	"向晚意不适，驱车登古原。夕阳无限好，只是近黄昏。",                         // 李商隐《登乐游原》
	"危楼高百尺，手可摘星辰。不敢高声语，恐惊天上人。",                         // 李白《夜宿山寺》
	"功盖三分国，名成八阵图。江流石不转，遗恨失吞吴。",                         // 杜甫《八阵图》
	"移舟泊烟渚，日暮客愁新。野旷天低树，江清月近人。",                         // 孟浩然《宿建德江》
	"绿蚁新醅酒，红泥小火炉。晚来天欲雪，能饮一杯无。",                         // 白居易《问刘十九》
	"众鸟高飞尽，孤云独去闲。相看两不厌，只有敬亭山。",                         // 李白《独坐敬亭山》
	"国破山河在，城春草木深。感时花溅泪，恨别鸟惊心。烽火连三月，家书抵万金。白头搔更短，浑欲不胜簪。", // 杜甫《春望》
	"空山新雨后，天气晚来秋。明月松间照，清泉石上流。竹喧归浣女，莲动下渔舟。随意春芳歇，王孙自可留。", // 王维《山居秋暝》
}

const (
	epochs      = 200 // 把全部材料从头到尾学多少遍（一遍叫一“轮”）
	learnRate   = 0.5 // 学习速度：每次猜错后，参数调整的幅度
	temperature = 0.8 // 写诗时的“大胆程度”：小于 1 更保守，更常选最有把握的字
)

// Model 是模型本身。
type Model struct {
	vocab []rune       // 认识的所有字。rune 是 Go 里表示“一个字符”的类型，一个汉字就是一个 rune
	index map[rune]int // 每个字对应的编号，比如 '床' → 0
	// W 是全部参数：W[a][b] 表示“看到第 a 个字之后，下一个是第 b 个字”的分数。
	// [][]float64 是“小数切片的切片”，就是一张二维表格。分数越高，模型越觉得会是这个字。
	W [][]float64
}

// probs 把“看到字 a 之后”的一行分数换算成概率（这个换算叫 softmax）：
// 每个分数取 e 的乘方，再除以总和，所有概率加起来正好是 1。
// temp 是温度：分数先除以温度再换算，温度越低，高分的字概率越集中。
func (m *Model) probs(a int, temp float64) []float64 { // (m *Model) 表示这是 Model 的方法；* 表示指针，用的是同一个模型
	row := m.W[a]
	maxv := row[0]
	for _, v := range row { // range 遍历切片：_ 是下标（不需要），v 是值
		maxv = max(maxv, v) // 先找最大值，减掉它再算 e 的乘方，避免数字太大溢出
	}
	p := make([]float64, len(row)) // make 创建长度为 len(row) 的小数切片，初始全是 0
	sum := 0.0
	for j, v := range row {
		p[j] = math.Exp((v - maxv) / temp)
		sum += p[j] // += 表示加上再存回去
	}
	for j := range p {
		p[j] /= sum // /= 表示除以再存回去
	}
	return p
}

// train 用一对字 (a, b) 学习一次：看到 a，正确答案是 b。
// 这就是整个“预训练”的核心，只有几行：
//
//	对每个可能的字 j：预测误差 = 模型给 j 的概率 − （j 是不是正确答案 ? 1 : 0）
//	然后把分数往减小误差的方向调：W[a][j] −= 学习速度 × 预测误差
//
// 正确答案的误差是负的，所以它的分数会升高；其他字的误差是正的，分数会降低。
// 猜得越离谱，误差越大，调得越多；已经猜得很准，就几乎不调。
func (m *Model) train(a, b int) {
	p := m.probs(a, 1)
	for j := range p {
		err := p[j] // 预测误差
		if j == b {
			err -= 1 // 正确答案：期望概率是 1
		}
		m.W[a][j] -= learnRate * err
	}
}

// sample 按概率随机挑一个字。allowed 规定哪些字可以选（写诗时，诗句中间不能出现标点）。
// allowed func(rune) bool 表示参数是一个函数：传进去一个字，返回能不能选。
func (m *Model) sample(a int, rng *rand.Rand, allowed func(rune) bool) int {
	p := m.probs(a, temperature)
	total := 0.0
	for j, v := range p {
		if allowed(m.vocab[j]) {
			total += v
		}
	}
	r := rng.Float64() * total // 在 0 到 total 之间随机取一个点，看它落在哪个字的区间里
	for j, v := range p {
		if !allowed(m.vocab[j]) {
			continue
		}
		r -= v
		if r <= 0 {
			return j
		}
	}
	return len(p) - 1
}

// isPunct 判断是不是标点或换行。
func isPunct(ch rune) bool {
	return ch == '，' || ch == '。' || ch == '\n' // || 表示“或”
}

// writePoem 写一首五言绝句：四句，每句五个字，句尾依次是 ， 。 ， 。
// 每个字都是模型根据前一个字猜出来的。
func (m *Model) writePoem(rng *rand.Rand) string {
	var sb strings.Builder                                 // strings.Builder 用来高效地一段一段拼接字符串
	prev := m.index['\n']                                  // 从“一首诗的开头”出发
	notPunct := func(ch rune) bool { return !isPunct(ch) } // 匿名函数：不是标点的字才能选
	for line := 0; line < 4; line++ {
		for k := 0; k < 5; k++ {
			prev = m.sample(prev, rng, notPunct)
			sb.WriteRune(m.vocab[prev]) // 把这个字加到末尾
		}
		end := '，'
		if line%2 == 1 { // % 是取余数：第 2、4 句结尾用句号
			end = '。'
		}
		sb.WriteRune(end)
		prev = m.index[end] // 下一个字要根据标点来猜
	}
	return sb.String()
}

// evaluate 在全部训练材料上考一次试，返回两个成绩：
// 猜中率：概率最高的那个字正好是正确答案的比例；
// 平均把握：模型给正确答案的概率，平均是多少。
func (m *Model) evaluate(pairs [][2]int) (float64, float64) { // [][2]int 是“两个整数一组”的切片
	hit, conf := 0, 0.0
	for _, pr := range pairs {
		p := m.probs(pr[0], 1)
		best := 0
		for j := range p {
			if p[j] > p[best] {
				best = j
			}
		}
		if best == pr[1] {
			hit++
		}
		conf += p[pr[1]]
	}
	n := float64(len(pairs))
	return float64(hit) / n * 100, conf / n * 100
}

// topNext 列出“看到字 ch 之后”模型认为最可能的 n 个字和概率。
func (m *Model) topNext(ch rune, n int) string {
	p := m.probs(m.index[ch], 1)
	ids := make([]int, len(p))
	for i := range ids {
		ids[i] = i
	}
	sort.Slice(ids, func(i, j int) bool { return p[ids[i]] > p[ids[j]] }) // 按概率从大到小排
	var parts []string
	for _, id := range ids[:n] { // ids[:n] 取前 n 个
		word := string(m.vocab[id]) // string(...) 把一个字转成字符串
		if word == "\n" {
			word = "（换行）" // 换行符直接打印会把排版弄乱，换成文字
		}
		parts = append(parts, fmt.Sprintf("%s %.0f%%", word, p[id]*100)) // %s 填入字符串，%.0f 是不带小数的数字，%% 打印一个百分号
	}
	return strings.Join(parts, "  ")
}

func main() {
	// 1. 把所有诗连成一长串，每首诗前面放一个换行，表示“一首诗开始了”
	text := []rune("\n" + strings.Join(corpus, "\n")) // []rune(...) 把字符串拆成一个个字

	// 2. 建立字表：给每个不同的字编号
	m := &Model{index: map[rune]int{}} // & 取地址，得到模型的指针
	for _, ch := range text {
		if _, ok := m.index[ch]; !ok { // ok 为 false 表示这个字还没编过号
			m.index[ch] = len(m.vocab)
			m.vocab = append(m.vocab, ch)
		}
	}
	V := len(m.vocab)

	// 3. 所有参数从 0 开始：每个字的分数都一样，相当于完全随机乱猜
	m.W = make([][]float64, V)
	for i := range m.W {
		m.W[i] = make([]float64, V)
	}

	// 4. 准备训练题：每相邻两个字是一道题，“看到前一个，猜后一个”
	var pairs [][2]int
	for i := 0; i+1 < len(text); i++ {
		pairs = append(pairs, [2]int{m.index[text[i]], m.index[text[i+1]]})
	}
	fmt.Printf("训练材料：%d 首诗，%d 个不同的字，%d 道“猜下一个字”的题，参数一共 %d 个\n\n",
		len(corpus), V, len(pairs), V*V)

	// show 打印当前成绩和一首诗。每次都用同一个随机种子写诗，所以诗的变化完全来自学习。
	show := func(ep int) {
		hit, conf := m.evaluate(pairs)
		poem := m.writePoem(rand.New(rand.NewSource(42)))
		fmt.Printf("【第 %3d 轮】猜中率 %4.1f%%  平均把握 %4.1f%%\n", ep, hit, conf)
		fmt.Println("  " + strings.Replace(poem, "。", "。\n  ", 1)) // 把第一个句号后面换行，排成两行；最后的 1 表示只替换一次
		fmt.Println()
	}

	show(0)
	checkpoints := map[int]bool{1: true, 3: true, 10: true, 50: true, 200: true}
	shuffle := rand.New(rand.NewSource(7))
	for ep := 1; ep <= epochs; ep++ {
		// 每一轮打乱题目顺序，避免模型只记住固定的出题顺序
		shuffle.Shuffle(len(pairs), func(i, j int) { pairs[i], pairs[j] = pairs[j], pairs[i] }) // a, b = b, a 是交换两个值
		for _, pr := range pairs {
			m.train(pr[0], pr[1])
		}
		if checkpoints[ep] {
			show(ep)
		}
	}

	fmt.Println("学完以后，看到一个字，它认为下一个字最可能是：")
	for _, ch := range []rune("明春白山孤") {
		fmt.Printf("  %c → %s\n", ch, m.topNext(ch, 4))
	}
}
