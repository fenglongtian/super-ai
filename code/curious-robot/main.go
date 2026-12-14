// 好奇心小机器人：没有任务、没有外部奖励，只靠“预测错了就有奖励”自己探索迷宫。
// 运行方法：在这个文件夹里执行 go run .
package main // 声明这个文件属于 main 包；main 包编译后是可以直接运行的程序

import ( // 导入要用的标准库，多个包写在括号里
	"fmt"       // 格式化输出，用来打印文字
	"math/rand" // 生成随机数
)

// maze 是迷宫地图。var 声明变量，[]string 表示“字符串切片”（长度可变的字符串列表）。
// '#' 是墙，'.' 是可以走的格子。每个字符串是迷宫的一行。
var maze = []string{
	"#################",
	"#.......#.......#",
	"#.#####.#.#####.#",
	"#.#...#...#...#.#",
	"#.#.#.#####.#.#.#",
	"#...#.......#...#",
	"#####.#####.#####",
	"#.....#...#.....#",
	"#.#####.#.#####.#",
	"#.......#.......#",
	"#################",
}

// moves 规定四个动作分别让坐标怎么变。[4][2]int 表示 4 行 2 列的整数数组。
// 每一项是 {行的变化, 列的变化}，顺序是：上、下、左、右。
var moves = [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}

const totalSteps = 1000 // const 声明常量，之后不能再改；机器人一共走多少步
const replayTimes = 5   // 每走一步，在“脑子里”把所有旧经验回放几遍

// Pos 表示一个位置。type 名字 struct{...} 定义一个新类型，里面有 R（行）和 C（列）两个整数字段。
type Pos struct{ R, C int }

// Key 表示“在某个位置做某个动作”这一对组合，用作 map 的键。
type Key struct {
	P Pos // 所在位置
	A int // 动作编号，0~3
}

// step 是环境的规则：在位置 p 做动作 a，返回实际到达的位置。
// func 函数名(参数名 参数类型) 返回类型 { ... } 是 Go 定义函数的写法。
func step(p Pos, a int) Pos {
	n := Pos{p.R + moves[a][0], p.C + moves[a][1]} // := 声明一个新变量并赋值；这里算出要去的格子
	if maze[n.R][n.C] == '#' {                     // maze[行][列] 取出那个格子的字符；单引号 '#' 表示一个字符
		return p // 是墙：原地不动
	}
	return n // 不是墙：走过去
}

// getQ 返回某个 (位置, 动作) 的“好奇价值”。从没试过的组合默认是 1.0，
// 含义：没试过，就一定猜不到结果，预计能拿到 1 分好奇奖励。
func getQ(q map[Key]float64, k Key) float64 { // map[Key]float64 是“键为 Key、值为小数”的映射表
	v, ok := q[k] // 从 map 取值会得到两个结果：值 v，以及这个键是否存在 ok（true 或 false）
	if !ok {      // ! 表示取反：键不存在时
		return 1.0
	}
	return v
}

// maxQ 返回位置 p 上四个动作中最大的好奇价值。
func maxQ(q map[Key]float64, p Pos) float64 {
	best := getQ(q, Key{p, 0}) // 先把动作 0 的值当作当前最大值
	for a := 1; a < 4; a++ {   // for 初始化; 条件; 每轮结束后执行 {...}，这是 Go 唯一的循环写法；a++ 表示 a 加 1
		if v := getQ(q, Key{p, a}); v > best { // if 后面可以先写一句赋值，用分号隔开，再写条件
			best = v // = 给已有变量重新赋值（:= 只在第一次声明时用）
		}
	}
	return best
}

// bestAction 选出好奇价值最大的动作；有几个动作一样大时，随机挑一个。
// rng *rand.Rand：* 表示“指针”，传进来的是随机数生成器本身的地址，函数里用的就是外面那一个生成器。
func bestAction(q map[Key]float64, p Pos, rng *rand.Rand) int {
	best := maxQ(q, p)
	var candidates []int // var 声明一个空的整数切片，用来装“并列最大”的动作
	for a := 0; a < 4; a++ {
		if getQ(q, Key{p, a}) == best {
			candidates = append(candidates, a) // append 把元素加到切片末尾，返回加完后的切片
		}
	}
	return candidates[rng.Intn(len(candidates))] // len 取长度；rng.Intn(n) 返回 0 到 n-1 之间的随机整数
}

// update 用一条已经试过的经验更新好奇价值（这种更新方法叫 Q-learning）。
// “好奇价值”的含义：以后再做这个动作，预计还能遇到多少惊讶。
// 试过的动作，世界模型已经能猜对结果，再做一次本身不会惊讶（奖励 0），
// 它的价值只来自：做完之后到达的位置，离“还没试过的东西”有多近。
// 新价值 = 0 + 0.9 × 下一个位置上最大的好奇价值
// 0.9 表示“远处的惊讶打九折”，所以越近的未知点，价值越高。
func update(q map[Key]float64, k Key, next Pos) {
	q[k] = 0.9 * maxQ(q, next) // 给 map 的某个键赋值；键不存在时会自动新建
}

// runCurious 让好奇机器人走 n 步。
// 返回两个结果：每一步之后“去过的格子数”，以及最后去过的格子集合。
// (返回类型1, 返回类型2) 是 Go 一个函数返回多个值的写法。
func runCurious(rng *rand.Rand, n int) ([]int, map[Pos]bool) {
	model := map[Key]Pos{}    // 世界模型：记住“在某位置做某动作，会到哪个位置”。map[...]...{} 创建一个空 map
	q := map[Key]float64{}    // 好奇价值表
	var tried []Key           // 试过的所有 (位置, 动作)，回放时从里面随机抽
	visited := map[Pos]bool{} // 去过的格子
	p := Pos{1, 1}            // 起点：第 1 行第 1 列
	visited[p] = true
	history := make([]int, n) // make 创建一个长度为 n 的整数切片，每个元素初始都是 0
	surprises := 0            // 一共惊讶了多少次

	for t := 0; t < n; t++ {
		a := bestAction(q, p, rng) // ② 定目标：挑最“好奇”的动作
		next := step(p, a)         // ③ 去尝试：在环境里真的做，看到结果
		k := Key{p, a}

		guess, known := model[k] // ④ 看结果：取出世界模型之前的预测；known 表示以前有没有试过
		if !known {              // 从没试过：加入“试过的清单”
			tried = append(tried, k)
		}
		if !known || guess != next { // || 表示“或”：没试过，或者猜错了
			surprises++ // ① 预测失败 = 惊讶一次，这就是好奇奖励
		}
		model[k] = next // ⑤ 更新世界模型：下次再来就能猜对

		// ⑤ 回放：把试过的所有经验在脑子里重新过几遍，更新好奇价值。
		// 作用是把“哪里还有没试过的东西”的信息，一格一格传遍整张地图。
		for i := 0; i < replayTimes; i++ {
			for _, old := range tried { // range 遍历切片：_ 是下标（不需要，丢掉），old 是元素
				update(q, old, model[old])
			}
		}

		p = next
		visited[p] = true
		history[t] = len(visited) // len 用在 map 上，得到 map 里有多少个键
	}
	fmt.Printf("（好奇机器人走 %d 步，一共惊讶了 %d 次）\n", n, surprises)
	return history, visited
}

// runRandom 让随机机器人走 n 步：每一步随便选一个方向，作为对照组。
func runRandom(rng *rand.Rand, n int) ([]int, map[Pos]bool) {
	visited := map[Pos]bool{}
	p := Pos{1, 1}
	visited[p] = true
	history := make([]int, n)
	for t := 0; t < n; t++ {
		p = step(p, rng.Intn(4)) // 随机选 0~3 中的一个动作
		visited[p] = true
		history[t] = len(visited)
	}
	return history, visited
}

// printMap 打印迷宫：█ 是墙，o 是去过的格子，空格是没去过的格子。
func printMap(title string, visited map[Pos]bool) {
	fmt.Println(title)
	for r, row := range maze { // range 遍历切片：r 是下标（第几行），row 是这一行的字符串
		line := ""
		for c, ch := range row { // range 遍历字符串：c 是位置，ch 是那个字符
			switch { // switch 后面不写变量时，会从上到下找第一个为 true 的 case
			case ch == '#':
				line += "█"
			case visited[Pos{r, c}]: // map 里没有这个键时，取出来的是 bool 的默认值 false
				line += "o"
			default: // 前面都不满足时执行
				line += " "
			}
		}
		fmt.Println(line)
	}
	fmt.Println()
}

// main 是程序的入口，go run 时从这里开始执行。
func main() {
	open := 0
	for _, row := range maze { // _ 表示这个值不需要，丢掉
		for _, ch := range row {
			if ch == '.' {
				open++
			}
		}
	}

	// rand.New(rand.NewSource(42)) 创建一个种子为 42 的随机数生成器；种子固定，每次运行结果都一样，方便对比。
	curHist, _ := runCurious(rand.New(rand.NewSource(42)), totalSteps)
	rndHist, _ := runRandom(rand.New(rand.NewSource(42)), totalSteps)

	fmt.Printf("迷宫里一共有 %d 个可走的格子\n\n", open) // Printf 按格式打印：%d 位置填入整数，\n 是换行
	fmt.Println("步数    好奇机器人      随机机器人")
	for _, s := range []int{25, 50, 100, 200, 400, 1000} { // []int{...} 直接写出一个整数切片
		c, r := curHist[s-1], rndHist[s-1] // 一行同时给两个变量赋值；下标从 0 开始，第 s 步在 s-1
		// %4d 表示整数至少占 4 个字符宽，用来对齐；%% 打印一个百分号
		fmt.Printf("%4d    %3d 格 (%3d%%)    %3d 格 (%3d%%)\n", s, c, c*100/open, r, r*100/open)
	}
	fmt.Println()

	// 同一个种子重新跑 100 步，前 100 步和上面完全一样，用来画出“走了 100 步时”的样子。
	_, curSeen := runCurious(rand.New(rand.NewSource(42)), 100)
	_, rndSeen := runRandom(rand.New(rand.NewSource(42)), 100)
	printMap("好奇机器人走了 100 步：", curSeen)
	printMap("随机机器人走了 100 步：", rndSeen)
}
