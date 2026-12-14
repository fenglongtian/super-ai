# 超级人工智能

网站：https://fenglongtian.github.io/super-ai/

超级人工智能怎么设计、怎么诞生、离我们还有多远：一份七层设计蓝图，一个能在浏览器里训练的写诗小模型，以及五个用 Go 写的小实验。

## 内容

| 目录 | 内容 |
| --- | --- |
| `blueprint/` | 超级智能设计蓝图：七层结构、各层现状、诞生路径、未来推演、风险、安全原则、研究顺序 |
| `poem-model/` | 学写诗的小模型：在浏览器里实时训练的迷你语言模型，附会长大的小人 |
| `experiments/` | 五个实验的说明、结果和截图 |
| `code/curious-robot/` | 好奇心迷宫机器人：只靠“预测错误”探索迷宫 |
| `code/curious-web/` | 好奇心上网学习器：在中文维基百科上自主选择读什么（需本机运行） |
| `code/curious-evolve/` | 进化好奇心：用进化算法寻找机器人的先天参数 |
| `code/mini-lm/` | 迷你语言模型：读 19 首唐诗学写诗 |
| `code/mini-lm/selfimprove/` | 自我改进：模型自己修改学习方法，对比两种考试标准 |

## 运行

需要 Go 1.22 或更新版本，只用标准库，代码带逐行中文注释。

```bash
cd code/curious-robot && go run .
cd code/curious-evolve && go run .
cd code/mini-lm && go run .
cd code/mini-lm && go run ./selfimprove
cd code/curious-web && go run .   # 然后打开 http://localhost:8090
```

上网学习器会访问 zh.wikipedia.org：只读、一次最多 30 篇、每篇间隔 3 秒，被限速时按网站要求等待。

## 说明

蓝图中的现状判断基于 2026 年底的公开研究；未来推演是推测，不是预测。训练用的唐诗均为公有领域作品。
