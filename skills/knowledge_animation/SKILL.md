---
description: "生成HTML形式的知识动画，通过可视化帮助理解抽象概念。当用户说'可视化'、'动画演示'、'看不懂'、'能不能画出来'、'动态展示'、'演示一下过程'、'做个动画'时使用。特别适合算法、数据结构、数学公式、物理过程等需要'看到'才能理解的内容。"
triggers:
  - "知识动画"
  - "动画演示"
  - "动画生成"
  - "可视化演示"
  - "HTML 动画"
  - "交互动画"
  - "动画展示"
---

# 知识动画 Skill

有些概念用文字很难解释清楚，但"看一遍"就能理解。这个技能通过生成可交互的 HTML 动画，帮助用户：
- **建立直觉**：抽象概念变成具体的视觉过程
- **理解步骤**：看到算法/过程的每一步如何执行
- **发现规律**：通过动态演示发现隐藏的模式
- **加深记忆**：视觉记忆比文字记忆更持久

## 为什么动画比静态图更有效

- **时间维度**：展示"变化过程"而非"最终状态"
- **因果关系**：清晰展示"做了什么 → 发生了什么"
- **交互探索**：用户可以暂停、回放、调整参数

## 适用场景判断

### ✅ 非常适合做动画的内容

**算法可视化**：
- 排序算法（冒泡、快速、归并、堆排序）
- 搜索算法（二分查找、BFS、DFS）
- 动态规划（背包问题、最长子序列）
- 图算法（最短路径、最小生成树）

**数据结构操作**：
- 栈和队列的入栈/出栈过程
- 链表的插入/删除操作
- 二叉树的遍历（前序、中序、后序）
- 哈希表的冲突解决

**数学概念**：
- 函数图像变化（y = ax² + bx + c 中参数的影响）
- 三角函数的周期性
- 导数的几何意义（切线）
- 积分的面积意义

**物理模拟**：
- 自由落体、抛物线运动
- 简谐振动、波的传播
- 碰撞和动量守恒

### ❌ 不适合做动画的内容

- 纯文字概念（如"什么是面向对象"）
- 静态的结构图（如"MVC 架构"）
- 需要大量代码的复杂系统

## 工作流程

### 1. 分析概念

确定：
- 核心概念是什么（如"冒泡排序"）
- 关键步骤有哪些（比较、交换）
- 用户的困惑点在哪里（为什么叫"冒泡"？）

### 2. 设计动画

规划：
- **视觉元素**：用什么图形表示（矩形条、圆圈、箭头）
- **颜色编码**：用颜色区分状态（正在比较=黄色，已排序=绿色）
- **动画节奏**：每步持续多久（太快看不清，太慢失去耐心）
- **交互控制**：播放、暂停、单步执行、调速

### 3. 生成 HTML

技术要求：
- **单文件**：所有 CSS 和 JS 内联，方便分享
- **原生技术**：使用 Canvas 或 SVG，不依赖外部库
- **响应式**：适配不同屏幕尺寸
- **可访问性**：提供文字说明，不只是动画

## 输出格式

> **⚠️ 重要：write_file 调用规范**
> `write_file` 工具需要 **两个** 必需参数：`path`（文件路径）和 `content`（HTML 内容）。
> **务必在一次调用中同时传递两个参数**，不要只传 path 而遗漏 content。
> 完整的 HTML 代码必须作为 `content` 参数的值传入。

生成完整的 HTML 文件，使用 `write_file` 工具保存：

```javascript
write_file({
  path: "animations/[概念名].html",
  content: `<!DOCTYPE html>
<html lang="zh-CN">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>[概念名] 动画演示</title>
    <style>
        /* 内联 CSS */
    </style>
</head>
<body>
    <div class="container">
        <h1>[概念名] 动画演示</h1>
        <canvas id="canvas"></canvas>
        <div class="controls">
            <button id="play">播放</button>
            <button id="pause">暂停</button>
            <button id="reset">重置</button>
            <input type="range" id="speed" min="1" max="10" value="5">
        </div>
        <div class="explanation">
            <h3>当前步骤</h3>
            <p id="step-text">点击播放开始</p>
        </div>
    </div>
    <script>
        // 内联 JavaScript
    </script>
</body>
</html>`
})
```

保存后告诉用户文件路径，让他们在浏览器中打开。

## 动画设计原则

### 1. 渐进式展示
不要一次展示所有内容，而是：
- 第一遍：只展示主流程
- 第二遍：加入细节和边界情况
- 第三遍：用户可以自己调整参数探索

### 2. 视觉层次
- **主角**：当前操作的元素（高亮、放大）
- **配角**：相关但不是焦点的元素（半透明）
- **背景**：已处理或未处理的元素（灰色）

### 3. 颜色语义
建立一致的颜色语言：
- 🔴 红色：错误、不满足条件
- 🟢 绿色：正确、已完成
- 🟡 黄色：正在处理、待定
- 🔵 蓝色：辅助信息、参考

### 4. 文字说明
动画旁边要有文字说明当前步骤：
```
当前步骤：比较 arr[2] 和 arr[3]
arr[2] = 5, arr[3] = 3
因为 5 > 3，所以交换它们
```

### 5. 控制节奏
- 默认速度：每步 1-2 秒（给用户思考时间）
- 提供调速滑块：1x - 10x
- 提供单步执行：让用户自己控制节奏

## 代码模板示例

### Canvas 动画模板

```javascript
const canvas = document.getElementById('canvas');
const ctx = canvas.getContext('2d');
let animationId = null;
let currentStep = 0;

// 数据和状态
const data = [5, 2, 8, 1, 9];
const steps = generateSteps(data); // 预先计算所有步骤

function draw() {
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    const step = steps[currentStep];

    // 绘制当前状态
    data.forEach((value, index) => {
        const x = index * 60 + 50;
        const y = canvas.height - value * 20;
        const color = getColor(index, step);

        ctx.fillStyle = color;
        ctx.fillRect(x, y, 40, value * 20);
        ctx.fillText(value, x + 15, y - 5);
    });

    // 更新说明文字
    document.getElementById('step-text').textContent = step.description;
}

function play() {
    if (currentStep < steps.length - 1) {
        currentStep++;
        draw();
        animationId = setTimeout(play, 1000 / speed);
    }
}

// 控制按钮
document.getElementById('play').onclick = play;
document.getElementById('pause').onclick = () => clearTimeout(animationId);
document.getElementById('reset').onclick = () => { currentStep = 0; draw(); };
```

## 常见场景示例

**场景1：冒泡排序**
- 用矩形条表示数组元素（高度=值）
- 黄色高亮正在比较的两个元素
- 交换时播放动画（两个条交换位置）
- 每轮结束后，最大的元素变绿色

**场景2：二叉树遍历**
- 用圆圈和连线表示树结构
- 遍历时，当前节点变黄色
- 已访问的节点变绿色
- 显示访问顺序的数字

**场景3：函数图像**
- 绘制坐标系
- 用滑块调整参数（a, b, c）
- 实时更新函数曲线
- 标注关键点（顶点、零点）

## 后续跟进

生成动画后：
- 询问用户是否理解了核心概念
- 如果还有疑问，可以调整动画（改变速度、增加标注）
- 建议用户自己修改参数，探索不同情况
