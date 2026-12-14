// 自我改进实验：让迷你语言模型自己改进自己的“学习方法”。
//
// 它能改的三个参数（学习方法）：
//
//	学习速度 LR、学几轮 Epochs、看前 2 个字的判断占多大比重 Lambda（其余比重给“只看前 1 个字”的判断）。
//
// 改进循环：每回合随机改一个参数 → 用新方法从头学一遍 → 考试 → 考得更好就保留，否则撤回。
//
// 同一个循环跑两次，只换“考试考什么”：
//
//	A 组：考背过的诗（训练材料本身）
//	B 组：考没见过的诗（验证集：3 首不给它学的诗）
//
// 最后两组都用另外 3 首谁都没见过的诗（测试集）做最终裁判。
//
// 运行方法：在 mini-lm 文件夹里执行 go run ./selfimprove
package main

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
)

// Poem 是一首诗：标题和正文。
type Poem struct{ Title, Text string }

// 训练集：13 首，给模型学
var trainSet = []Poem{
	{"静夜思", "床前明月光，疑是地上霜。举头望明月，低头思故乡。"},
	{"春晓", "春眠不觉晓，处处闻啼鸟。夜来风雨声，花落知多少。"},
	{"登鹳雀楼", "白日依山尽，黄河入海流。欲穷千里目，更上一层楼。"},
	{"相思", "红豆生南国，春来发几枝。愿君多采撷，此物最相思。"},
	{"鹿柴", "空山不见人，但闻人语响。返景入深林，复照青苔上。"},
	{"江雪", "千山鸟飞绝，万径人踪灭。孤舟蓑笠翁，独钓寒江雪。"},
	{"悯农·其二", "锄禾日当午，汗滴禾下土。谁知盘中餐，粒粒皆辛苦。"},
	{"悯农·其一", "春种一粒粟，秋收万颗子。四海无闲田，农夫犹饿死。"},
	{"寻隐者不遇", "松下问童子，言师采药去。只在此山中，云深不知处。"},
	{"竹里馆", "独坐幽篁里，弹琴复长啸。深林人不知，明月来相照。"},
	{"鸟鸣涧", "人闲桂花落，夜静春山空。月出惊山鸟，时鸣春涧中。"},
	{"春望", "国破山河在，城春草木深。感时花溅泪，恨别鸟惊心。烽火连三月，家书抵万金。白头搔更短，浑欲不胜簪。"},
	{"山居秋暝", "空山新雨后，天气晚来秋。明月松间照，清泉石上流。竹喧归浣女，莲动下渔舟。随意春芳歇，王孙自可留。"},
}

// 验证集：3 首，B 组用它来判断“改得好不好”
var valSet = []Poem{
	{"夜宿山寺", "危楼高百尺，手可摘星辰。不敢高声语，恐惊天上人。"},
	{"八阵图", "功盖三分国，名成八阵图。江流石不转，遗恨失吞吴。"},
	{"登乐游原", "向晚意不适，驱车登古原。夕阳无限好，只是近黄昏。"},
}

// 测试集：3 首，只在最后用一次，谁都不许拿它来调参数
var testSet = []Poem{
	{"宿建德江", "移舟泊烟渚，日暮客愁新。野旷天低树，江清月近人。"},
	{"问刘十九", "绿蚁新醅酒，红泥小火炉。晚来天欲雪，能饮一杯无。"},
	{"独坐敬亭山", "众鸟高飞尽，孤云独去闲。相看两不厌，只有敬亭山。"},
}

// Method 是“学习方法”，也就是模型能自己改的三个参数。
type Method struct {
	LR     float64 // 学习速度
	Epochs int     // 学几轮
	Lambda float64 // 看前 2 个字的判断占的比重，0~1
}

func (m Method) String() string {
	return fmt.Sprintf("学习速度 %.2f，学 %d 轮，看前 2 个字的比重 %.0f%%", m.LR, m.Epochs, m.Lambda*100)
}

// 全部诗共用一张字表，这样没学过的诗里的字，模型至少“知道有这个字”
var (
	vocab []rune
	index = map[rune]int{} // map[rune]int{} 创建空 map：字 → 编号
	V     int
)

// triple 是一道题：看到前前一个字 a、前一个字 b，猜下一个字 c。
type triple struct{ a, b, c int }

// makeTriples 把一组诗变成题目。每首诗前面放两个换行，表示“诗开始了”。
func makeTriples(set []Poem) []triple {
	var out []triple
	for _, p := range set {
		seq := []rune("\n\n" + p.Text) // []rune 把字符串拆成一个个字
		for i := 2; i < len(seq); i++ {
			out = append(out, triple{index[seq[i-2]], index[seq[i-1]], index[seq[i]]})
		}
	}
	return out
}

// Model 有两张分数表：
// W1[b] 是只看前 1 个字 b 时，下一个字的分数；
// W2[{a,b}] 是看前 2 个字 a、b 时，下一个字的分数（只为训练材料里出现过的两字组合建表）。
type Model struct {
	W1     [][]float64
	W2     map[[2]int][]float64 // 键是 [2]int：两个整数组成的数组，可以直接当 map 的键
	Lambda float64
}

// softmax 把分数换算成概率，总和为 1。
func softmax(row []float64) []float64 {
	mx := math.Inf(-1) // 负无穷，任何数都比它大
	for _, v := range row {
		mx = max(mx, v)
	}
	p := make([]float64, len(row))
	sum := 0.0
	for j, v := range row {
		p[j] = math.Exp(v - mx)
		sum += p[j]
	}
	for j := range p {
		p[j] /= sum
	}
	return p
}

// step 用一道题学一次：猜错多少就改多少（和 mini-lm 里完全相同的规则）。
func step(row []float64, c int, lr float64) {
	p := softmax(row)
	for j := range p {
		err := p[j]
		if j == c {
			err -= 1
		}
		row[j] -= lr * err
	}
}

// train 按学习方法 m，在题目 data 上从零开始训练一个模型。
// 随机种子固定，所以同一个方法每次训练结果都一样，比较才公平。
func train(m Method, data []triple) *Model {
	md := &Model{W1: make([][]float64, V), W2: map[[2]int][]float64{}, Lambda: m.Lambda}
	for i := range md.W1 {
		md.W1[i] = make([]float64, V)
	}
	for _, t := range data {
		k := [2]int{t.a, t.b}
		if _, ok := md.W2[k]; !ok {
			md.W2[k] = make([]float64, V)
		}
	}
	order := append([]triple(nil), data...) // 复制一份题目，打乱顺序时不影响原来的
	rng := rand.New(rand.NewSource(1))
	for ep := 0; ep < m.Epochs; ep++ {
		rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
		for _, t := range order {
			step(md.W1[t.b], t.c, m.LR)
			step(md.W2[[2]int{t.a, t.b}], t.c, m.LR)
		}
	}
	return md
}

// predict 给出看到 a、b 之后，下一个字的概率。
// 两种判断按 Lambda 混合；如果这两个字的组合从没见过，就只用“看前 1 个字”的判断。
func (md *Model) predict(a, b int) []float64 {
	p1 := softmax(md.W1[b])
	row, ok := md.W2[[2]int{a, b}]
	if !ok || md.Lambda == 0 {
		return p1
	}
	p2 := softmax(row)
	for j := range p1 {
		p1[j] = md.Lambda*p2[j] + (1-md.Lambda)*p1[j]
	}
	return p1
}

// score 考试：模型给正确答案的平均概率（百分比），也就是“平均把握”。
func (md *Model) score(data []triple) float64 {
	total := 0.0
	for _, t := range data {
		total += md.predict(t.a, t.b)[t.c]
	}
	return total / float64(len(data)) * 100
}

// copyRate 让模型写 n 首五言绝句，统计有多少句是从训练材料里原样照搬的。
func (md *Model) copyRate(n int, trainLines map[string]bool) (float64, string) {
	rng := rand.New(rand.NewSource(42))
	nl, comma, stop := index['\n'], index['，'], index['。']
	copied, lines := 0, 0
	var sample string
	for k := 0; k < n; k++ {
		a, b := nl, nl
		var poem strings.Builder
		for l := 0; l < 4; l++ {
			var line []rune
			for c := 0; c < 5; c++ {
				p := md.predict(a, b)
				p[nl], p[comma], p[stop] = 0, 0, 0 // 诗句中间不能出现标点
				tot := 0.0
				for _, v := range p {
					tot += v
				}
				r, pick := rng.Float64()*tot, 0
				for j, v := range p {
					pick = j
					if r -= v; r <= 0 {
						break
					}
				}
				line = append(line, vocab[pick])
				a, b = b, pick
			}
			lines++
			if trainLines[string(line)] {
				copied++
			}
			end := comma
			if l%2 == 1 {
				end = stop
			}
			poem.WriteString(string(line) + string(vocab[end]))
			a, b = b, end
		}
		if k == 0 {
			sample = poem.String()
		}
	}
	return float64(copied) / float64(lines) * 100, sample
}

// mutate 随机改一个参数。
func mutate(m Method, rng *rand.Rand) Method {
	switch rng.Intn(3) { // 随机挑 0、1、2 中的一个
	case 0:
		f := 1.2 + rng.Float64()*0.8 // 乘或除以 1.2~2.0
		if rng.Intn(2) == 0 {
			m.LR *= f
		} else {
			m.LR /= f
		}
		m.LR = min(max(m.LR, 0.02), 3)
	case 1:
		m.Epochs += (rng.Intn(2)*2 - 1) * (20 + rng.Intn(60)) // 加或减 20~79 轮
		m.Epochs = min(max(m.Epochs, 5), 300)
	case 2:
		m.Lambda += (rng.Float64()*2 - 1) * 0.3
		m.Lambda = min(max(m.Lambda, 0), 1)
	}
	return m
}

// improve 是自我改进循环。objective 是一个函数：给一个训练好的模型，返回它的考试分数。
func improve(name string, start Method, rounds int, objective func(*Model) float64, data []triple) Method {
	fmt.Printf("===== %s =====\n", name)
	best := start
	bestScore := objective(train(best, data))
	fmt.Printf("  起点：%v  → 考试 %.1f 分\n", best, bestScore)
	rng := rand.New(rand.NewSource(3))
	for r := 1; r <= rounds; r++ {
		cand := mutate(best, rng)
		s := objective(train(cand, data))
		if s > bestScore {
			fmt.Printf("  第 %2d 回合 保留：%v  → %.1f 分\n", r, cand, s)
			best, bestScore = cand, s
		}
	}
	fmt.Println()
	return best
}

func main() {
	all := append(append(append([]Poem{}, trainSet...), valSet...), testSet...)
	for _, p := range all {
		for _, ch := range "\n" + p.Text {
			if _, ok := index[ch]; !ok {
				index[ch] = len(vocab)
				vocab = append(vocab, ch)
			}
		}
	}
	V = len(vocab)

	trainData, valData, testData := makeTriples(trainSet), makeTriples(valSet), makeTriples(testSet)
	trainLines := map[string]bool{} // 训练材料里的每一句，用来检查“照搬”
	for _, p := range trainSet {
		for _, part := range strings.FieldsFunc(p.Text, func(r rune) bool { return r == '，' || r == '。' }) {
			trainLines[part] = true
		}
	}
	fmt.Printf("字表 %d 个字；训练 %d 道题，验证 %d 道，测试 %d 道\n\n", V, len(trainData), len(valData), len(testData))

	human := Method{LR: 0.5, Epochs: 200, Lambda: 0} // 我手工定的方法，也是两组的起点
	const rounds = 40

	// 两种“考试”。func(md *Model) float64 { ... } 是匿名函数，当作参数传进 improve。
	a := improve("A 组：考背过的诗", human, rounds, func(md *Model) float64 { return md.score(trainData) }, trainData)
	b := improve("B 组：考没见过的诗", human, rounds, func(md *Model) float64 { return md.score(valData) }, trainData)

	fmt.Println("===== 最终裁判：3 首谁都没见过的诗 =====")
	fmt.Println("（考背过的 / 考验证集 / 考测试集，单位：平均把握 %；照搬率 = 写 10 首诗里原样抄训练材料的句子比例）")
	for _, c := range []struct {
		name string
		m    Method
	}{{"我手工定的", human}, {"A 组改出来的", a}, {"B 组改出来的", b}} {
		md := train(c.m, trainData)
		cr, sample := md.copyRate(10, trainLines)
		fmt.Printf("  %-8s 背过的 %5.1f  验证 %5.1f  测试 %5.1f  照搬率 %3.0f%%  例：%s\n",
			c.name, md.score(trainData), md.score(valData), md.score(testData), cr, sample)
		fmt.Printf("           方法：%v\n", c.m)
	}
}
