package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// printUsage 打印命令行帮助信息
func printUsage() {
	fmt.Println("漫画下载器 - 使用说明")
	fmt.Println()
	fmt.Println("交互模式（推荐）:")
	fmt.Println("  ./comic_crawler")
	fmt.Println()
	fmt.Println("命令行模式:")
	fmt.Println("  ./comic_crawler -download <漫画URL> [目录]  下载漫画")
	fmt.Println()
	fmt.Println("示例:")
	fmt.Println("  ./comic_crawler -download https://comic.acgn.cc/manhua-pohuaishou.htm")
	fmt.Println("  ./comic_crawler -download https://comic.acgn.cc/manhua-pohuaishou.htm ./downloads")
}

// interactiveCLI 启动交互式命令行界面
func interactiveCLI() {
	crawler := NewComicCrawler()
	reader := bufio.NewReader(os.Stdin)

	// 打印欢迎界面
	fmt.Println("╔══════════════════════════════════════════╗")
	fmt.Println("║     漫画下载器 - comic.acgn.cc          ║")
	fmt.Println("╚══════════════════════════════════════════╝")
	fmt.Println()
	fmt.Println("说明：")
	fmt.Println("  本程序只支持粘贴漫画详情页 URL，不再提供搜索功能。")
	fmt.Println("  请在浏览器中打开 comic.acgn.cc，找到漫画后复制详情页链接粘贴到本程序。")
	fmt.Println()

	// 主循环
	for {
		fmt.Println("\n┌────────────────────────────────────────┐")
		fmt.Println("│ 请粘贴漫画详情页 URL（q 退出）：       │")
		fmt.Println("│ （示例：https://comic.acgn.cc/manhua-xxx.htm）│")
		fmt.Println("└────────────────────────────────────────┘")
		fmt.Print(">>> ")

		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(input)

		// 退出检测
		if input == "q" || input == "quit" || input == "exit" {
			fmt.Println("\n再见！")
			break
		}

		// 调试模式切换
		if input == "debug" {
			crawler.SetDebug(true)
			fmt.Println("调试模式已开启")
			continue
		}

		if input == "" {
			fmt.Println("输入不能为空")
			continue
		}

		// URL 有效性校验
		if !isValidComicURL(input) {
			fmt.Println("无效的漫画详情页 URL，请确认链接格式类似：")
			fmt.Println("  https://comic.acgn.cc/manhua-xxx.htm")
			continue
		}

		selectedURL := input
		fmt.Println("\n检测到有效 URL，开始解析...")

		// 解析漫画信息
		comic, err := crawler.ParseComicDetail(selectedURL)
		if err != nil {
			fmt.Printf("解析漫画失败: %v\n", err)
			continue
		}

		fmt.Printf("漫画标题: %s\n", comic.Title)
		fmt.Printf("总章节数: %d\n", len(comic.Chapters))

		if len(comic.Chapters) == 0 {
			fmt.Println("\n警告：未识别到任何章节，可能：")
			fmt.Println("1. 该漫画确实没有章节（例如只有单页）；")
			fmt.Println("2. 网站结构变化，需要更新选择器；")
			fmt.Println("3. 章节标题格式比较特殊，需要调整过滤规则。")
			continue
		}

		// 显示部分章节列表
		fmt.Println("\n章节列表（前10个）:")
		fmt.Println("┌────┬──────────────────────────────────────────┐")
		maxShow := 10
		if len(comic.Chapters) < maxShow {
			maxShow = len(comic.Chapters)
		}
		for i := 0; i < maxShow; i++ {
			title := comic.Chapters[i].Title
			if len(title) > 40 {
				title = title[:37] + "..."
			}
			fmt.Printf("│ %2d │ %-40s │\n", i+1, title)
		}
		if len(comic.Chapters) > 10 {
			fmt.Printf("│ .. │ 还有 %d 章...                          │\n", len(comic.Chapters)-10)
		}
		fmt.Println("└────┴──────────────────────────────────────────┘")

		// 获取用户参数：目录、并发数、范围
		fmt.Print("\n输出目录（回车使用 ./comics）：")
		outputDir, _ := reader.ReadString('\n')
		outputDir = strings.TrimSpace(outputDir)
		if outputDir == "" {
			outputDir = "./comics"
		}

		fmt.Print("并发数（回车使用 5）：")
		concurrencyStr, _ := reader.ReadString('\n')
		concurrencyStr = strings.TrimSpace(concurrencyStr)
		concurrency := 5
		if concurrencyStr != "" {
			fmt.Sscanf(concurrencyStr, "%d", &concurrency)
			if concurrency < 1 {
				concurrency = 1
			}
			if concurrency > 10 {
				concurrency = 10
			}
		}

		fmt.Print("起始章节（回车下载全部）：")
		startStr, _ := reader.ReadString('\n')
		startStr = strings.TrimSpace(startStr)
		startChapter := 0
		if startStr != "" {
			fmt.Sscanf(startStr, "%d", &startChapter)
		}

		endChapter := 0
		if startChapter > 0 {
			fmt.Print("结束章节（回车下载到最后一章）：")
			endStr, _ := reader.ReadString('\n')
			endStr = strings.TrimSpace(endStr)
			if endStr != "" {
				fmt.Sscanf(endStr, "%d", &endChapter)
			}
		}

		// 参数确认
		fmt.Printf("\n输出目录: %s\n", outputDir)
		fmt.Printf("并发数: %d\n", concurrency)
		if startChapter > 0 {
			fmt.Printf("下载范围: 第%d章", startChapter)
			if endChapter > 0 {
				fmt.Printf(" 到 第%d章", endChapter)
			}
			fmt.Println()
		} else {
			fmt.Println("下载范围: 全部章节")
		}

		fmt.Print("\n确认开始下载？(y/n): ")
		confirm, _ := reader.ReadString('\n')
		confirm = strings.TrimSpace(confirm)

		if confirm != "y" && confirm != "yes" && confirm != "Y" {
			fmt.Println("已取消下载")
			continue
		}

		// 执行下载
		err = crawler.downloadComic(selectedURL, outputDir, concurrency, startChapter, endChapter)
		if err != nil {
			fmt.Printf("\n下载出错: %v\n", err)
		}

		fmt.Println("\n按回车键继续，或输入 q 退出...")
		continueChoice, _ := reader.ReadString('\n')
		continueChoice = strings.TrimSpace(continueChoice)
		if continueChoice == "q" || continueChoice == "quit" {
			break
		}
	}
}
