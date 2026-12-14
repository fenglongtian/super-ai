// 进化好奇心：不再由人来定好奇机器人的“先天设定”，而是让进化去找。
//
// 外层（进化）：一群机器人，每个带着不同的基因（先天设定）。表现好的留下来繁殖，差的淘汰。
// 内层（一生）：每个机器人带着自己的基因，在随机迷宫里走 200 步，靠好奇心探索。
//
// 运行方法：在这个文件夹里执行 go run .
package main // main 包编译后是可以直接运行的程序

import ( // 导入要用的标准库
	"fmt"       // 打印文字
	"math/rand" // 随机数
	"sort"      // 排序
	"strings"   // 字符串处理，这里用 strings.Repeat 画条形
)

// const ( ... ) 一次声明多个常量（值不能再改）。
const (
	mazeW       = 21  // 迷宫宽度（字符数），必须是奇数
	mazeH       = 15  // 迷宫高度（字符数），必须是奇数
	lifeSteps   = 200 // 每个机器人一生走多少步
	popSize     = 24  // 每一代有多少个机器人
	generations = 30  // 一共进化多少代
	mazesPerGen = 4   // 每一代用几个新迷宫来考试（取平均分）
	keepBest    = 6   // 每一代最好的几个原样保留到下一代
	parentPool  = 12  // 从最好的前几名里挑父母
	replayCost  = 1.5 // 每多回放一遍扣多少分，代表思考消耗的能量
	testMazes   = 30  // 进化结束后，用多少个全新迷宫做最终测试
)

// moves 是四个动作分别让坐标怎么变：上、下、左、右。[4][2]int 表示 4 行 2 列的整数数组。
var moves = [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}

// Genome 是基因，也就是机器人的“先天设定”。type 名字 struct{...} 定义一个新类型。
type Genome struct {
	Gamma   float64 // 远见：远处的好奇点打几折，0~0.99。0 表示只看眼前，越接近 1 越会为远处的未知规划路线
	Replay  int     // 回放遍数：每走一步，在脑子里把旧经验过几遍，0~8
	Epsilon float64 // 随性：每一步有多大概率不管好奇心，随便走，0~0.5
}

// String 让 Genome 打印成好读的样子。fmt 打印 Genome 时会自动调用这个方法。
// (g Genome) 写在 func 和函数名之间，表示这是 Genome 类型的方法。
func (g Genome) String() string {
	return fmt.Sprintf("远见 %.2f  回放 %d 遍  随性 %.2f", g.Gamma, g.Replay, g.Epsilon) // Sprintf 按格式拼出字符串并返回；%.2f 保留两位小数
}

// Maze 是一个迷宫。
type Maze struct {
	grid [][]byte // [][]byte 是“字节切片的切片”，相当于二维表格：grid[行][列] 是一个字符，'#' 墙，'.' 路
	open int      // 一共有几个可以走的格子
}

// newMaze 随机生成一个迷宫。
// 方法：从起点出发，每次随机挑一个没去过的方向，打通中间的墙往前走；走不通就退回去。
// 这样生成的迷宫任意两点之间只有一条路。最后再随机拆掉几面墙，让迷宫出现环路，更难一些。
func newMaze(rng *rand.Rand) *Maze { // *rand.Rand 和 *Maze 里的 * 表示“指针”，传递的是同一个东西，不是复制一份
	g := make([][]byte, mazeH) // make 创建一个长度为 mazeH 的切片，每个元素先是空的
	for r := range g {         // range 一个切片只写一个变量时，得到的是下标 0,1,2...
		g[r] = []byte(strings.Repeat("#", mazeW)) // strings.Repeat 把 "#" 重复 mazeW 次；[]byte(...) 把字符串转成可修改的字节切片
	}

	type cell struct{ r, c int } // 类型也可以定义在函数里面，只在这个函数内可用
	stack := []cell{{1, 1}}      // 用切片当“栈”：往末尾放，从末尾取
	g[1][1] = '.'
	for len(stack) > 0 { // for 后面只写条件，相当于其他语言的 while
		cur := stack[len(stack)-1] // 取栈顶（最后一个元素），但先不拿走
		var choices []int          // 还能去的方向
		for a, mv := range moves { // range 数组：a 是下标，mv 是元素
			r, c := cur.r+mv[0]*2, cur.c+mv[1]*2 // 每次走两格：中间那格是墙
			if r > 0 && r < mazeH-1 && c > 0 && c < mazeW-1 && g[r][c] == '#' {
				choices = append(choices, a) // append 把元素加到切片末尾
			}
		}
		if len(choices) == 0 {
			stack = stack[:len(stack)-1] // 无路可走：把栈顶拿掉，退回上一个格子
			continue                     // 直接进入下一轮循环
		}
		mv := moves[choices[rng.Intn(len(choices))]] // rng.Intn(n) 返回 0 到 n-1 的随机整数
		g[cur.r+mv[0]][cur.c+mv[1]] = '.'            // 打通中间的墙
		next := cell{cur.r + mv[0]*2, cur.c + mv[1]*2}
		g[next.r][next.c] = '.'
		stack = append(stack, next)
	}

	// 随机拆掉 12 面墙，制造环路
	for i := 0; i < 12; i++ {
		r, c := 1+rng.Intn(mazeH-2), 1+rng.Intn(mazeW-2)
		if g[r][c] == '#' && (r%2 == 1) != (c%2 == 1) { // % 是取余数；行列一奇一偶的位置才是两个格子之间的墙
			g[r][c] = '.'
		}
	}

	m := &Maze{grid: g} // & 取地址：创建一个 Maze 并得到它的指针
	for _, row := range g {
		for _, ch := range row {
			if ch == '.' {
				m.open++
			}
		}
	}
	return m
}

// step 是环境规则：在位置 p 做动作 a，返回实际到达的位置。
// 位置用一个整数表示：p = 行 × 宽度 + 列，这样可以直接当数组下标，比 map 快很多。
func (m *Maze) step(p, a int) int { // p, a int：两个参数类型相同，类型只写一次
	r, c := p/mazeW+moves[a][0], p%mazeW+moves[a][1] // p/mazeW 是行（整数除法），p%mazeW 是列
	if m.grid[r][c] == '#' {
		return p // 撞墙，原地不动
	}
	return r*mazeW + c
}

// live 让一个带着基因 g 的好奇机器人在迷宫 m 里过完一生，返回探索了百分之多少的格子。
// 学习方法和 curious-robot 里一样：没试过的动作好奇值是 1；试过的，好奇值 = 远见 × 到达位置上最大的好奇值。
func live(g Genome, m *Maze, rng *rand.Rand) float64 {
	n := mazeW * mazeH * 4  // 所有 (位置, 动作) 组合的数量
	model := make([]int, n) // 世界模型：model[位置*4+动作] = 会到达的位置；-1 表示没试过
	q := make([]float64, n) // 好奇价值表
	for i := range model {
		model[i] = -1
	}
	var tried []int                      // 试过的 (位置, 动作) 编号
	visited := make([]bool, mazeW*mazeH) // 去过的格子
	p := 1*mazeW + 1                     // 起点：第 1 行第 1 列
	visited[p] = true
	count := 1

	// getQ 和 maxQ 是定义在函数里面的匿名函数，可以直接使用外面的 model 和 q 变量
	getQ := func(k int) float64 {
		if model[k] < 0 {
			return 1 // 没试过：预计会惊讶
		}
		return q[k]
	}
	maxQ := func(pos int) float64 {
		best := getQ(pos * 4)
		for a := 1; a < 4; a++ {
			best = max(best, getQ(pos*4+a)) // max 返回较大的那个
		}
		return best
	}

	for t := 0; t < lifeSteps; t++ {
		var a int                      // 声明变量 a，先是默认值 0
		if rng.Float64() < g.Epsilon { // rng.Float64() 返回 0 到 1 之间的随机小数
			a = rng.Intn(4) // 随性：随便走
		} else {
			best := maxQ(p)
			var ties []int
			for b := 0; b < 4; b++ {
				if getQ(p*4+b) == best {
					ties = append(ties, b)
				}
			}
			a = ties[rng.Intn(len(ties))] // 好奇心：在最好奇的几个动作里随机挑一个
		}

		next := m.step(p, a)
		k := p*4 + a
		if model[k] < 0 {
			tried = append(tried, k)
		}
		model[k] = next                 // 更新世界模型
		q[k] = g.Gamma * maxQ(next)     // 用这一步的真实经验更新一次
		for i := 0; i < g.Replay; i++ { // 再在脑子里回放 Replay 遍
			for _, old := range tried {
				q[old] = g.Gamma * maxQ(model[old])
			}
		}

		p = next
		if !visited[p] {
			visited[p] = true
			count++
		}
	}
	return float64(count) * 100 / float64(m.open) // float64(...) 把整数转成小数，才能算出带小数的百分比
}

// fitness 是适应度：在几个迷宫里的平均探索百分比，减去思考的代价。
// mazes []*Maze 是“迷宫指针的切片”。
func fitness(g Genome, mazes []*Maze, rng *rand.Rand) float64 {
	total := 0.0
	for _, m := range mazes {
		total += live(g, m, rng) // += 是“加上再存回去”
	}
	return total/float64(len(mazes)) - replayCost*float64(g.Replay)
}

// randomGenome 随机生成一个基因，用于第 1 代。
func randomGenome(rng *rand.Rand) Genome {
	return Genome{Gamma: rng.Float64() * 0.99, Replay: rng.Intn(9), Epsilon: rng.Float64() * 0.5}
}

// clamp 把 x 限制在 lo 到 hi 之间。
func clamp(x, lo, hi float64) float64 {
	return min(max(x, lo), hi)
}

// mutate 变异：在父母的基因上做小小的随机改变。
func mutate(g Genome, rng *rand.Rand) Genome {
	g.Gamma = clamp(g.Gamma+rng.NormFloat64()*0.08, 0, 0.99) // NormFloat64 返回正态分布的随机数，大多在 -1 到 1 之间，偶尔更大
	g.Epsilon = clamp(g.Epsilon+rng.NormFloat64()*0.04, 0, 0.5)
	if rng.Float64() < 0.3 { // 30% 的概率改变回放遍数
		g.Replay += rng.Intn(3) - 1 // 加 -1、0 或 1
		g.Replay = min(max(g.Replay, 0), 8)
	}
	return g // g 是传进来的副本，改它不影响父母
}

// makeMazes 生成 n 个新迷宫。
func makeMazes(n int, rng *rand.Rand) []*Maze {
	list := make([]*Maze, n)
	for i := range list {
		list[i] = newMaze(rng)
	}
	return list
}

// scored 是一个基因加上它的分数，排序时用。
type scored struct {
	g   Genome
	fit float64
}

func main() {
	rng := rand.New(rand.NewSource(7)) // 固定种子 7，每次运行结果都一样，方便对照

	pop := make([]Genome, popSize) // 第 1 代：全部随机
	for i := range pop {
		pop[i] = randomGenome(rng)
	}

	fmt.Println("代数  最好分数  平均分数  平均分数走势            最好的基因")
	var best scored
	for gen := 1; gen <= generations; gen++ {
		mazes := makeMazes(mazesPerGen, rng) // 每一代都换新迷宫：只有真正通用的先天设定才能一直得高分

		results := make([]scored, popSize)
		sum := 0.0
		for i, g := range pop {
			results[i] = scored{g, fitness(g, mazes, rng)}
			sum += results[i].fit
		}
		// sort.Slice 按规则排序；func(i, j int) bool 是匿名函数，回答“第 i 个是否排在第 j 个前面”
		sort.Slice(results, func(i, j int) bool { return results[i].fit > results[j].fit })
		best = results[0]
		avg := sum / popSize

		bar := strings.Repeat("█", max(int(avg/4), 0))                                   // 每 4 分画一格；int(...) 把小数转成整数（直接舍掉小数）
		fmt.Printf("%3d   %6.1f   %6.1f   %-22s  %v\n", gen, best.fit, avg, bar, best.g) // %-22s 字符串左对齐占 22 格；%v 按默认格式打印（会调用 Genome 的 String 方法）

		// 生下一代：前 keepBest 名原样保留，其余由前 parentPool 名随机挑一个当父母，变异后得到
		next := make([]Genome, 0, popSize) // make 的第三个参数是预留容量：长度 0，最多先预留 popSize 个位置
		for i := 0; i < keepBest; i++ {
			next = append(next, results[i].g)
		}
		for len(next) < popSize {
			parent := results[rng.Intn(parentPool)].g
			next = append(next, mutate(parent, rng))
		}
		pop = next
	}

	// 最终测试：用 30 个全新的迷宫，比较三种机器人
	fmt.Println()
	fmt.Printf("最终测试（%d 个从没见过的新迷宫，每个走 %d 步）：\n", testMazes, lifeSteps)
	test := makeMazes(testMazes, rng)
	contenders := []struct { // 匿名结构体的切片：每一项有名字和基因
		name string
		g    Genome
	}{
		{"随机乱走", Genome{Gamma: 0, Replay: 0, Epsilon: 1}},
		{"人工设定（我凭感觉定的）", Genome{Gamma: 0.9, Replay: 5, Epsilon: 0}},
		{"对照：完全没有远见", Genome{Gamma: 0, Replay: 1, Epsilon: 0}},
		{"对照：完全不回放", Genome{Gamma: 0.2, Replay: 0, Epsilon: 0}},
		{"对照：远见极小 0.01", Genome{Gamma: 0.01, Replay: 1, Epsilon: 0}},
		{"进化出来的", best.g},
	}
	for _, c := range contenders {
		cover := 0.0
		for _, m := range test {
			cover += live(c.g, m, rng)
		}
		cover /= testMazes
		fmt.Printf("  %-14s 探索 %5.1f%%  扣除思考代价后 %5.1f 分   （%v）\n",
			c.name, cover, cover-replayCost*float64(c.g.Replay), c.g)
	}
}
