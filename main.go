package main

import (
	"fmt"
	"os"
)

func main() {
	// 如果带有命令行参数
	if len(os.Args) > 1 {
		if os.Args[1] == "-h" || os.Args[1] == "--help" {
			printUsage()
			return
		}

		crawler := NewComicCrawler()

		// 快速下载模式: -download <url> [dir]
		if len(os.Args) >= 3 && os.Args[1] == "-download" {
			comicURL := os.Args[2]
			outputDir := "./comics"
			if len(os.Args) >= 4 {
				outputDir = os.Args[3]
			}
			err := crawler.downloadComic(comicURL, outputDir, 5, 0, 0)
			if err != nil {
				fmt.Printf("下载失败: %v\n", err)
				os.Exit(1)
			}
			return
		}

		printUsage()
		return
	}

	// 默认启动交互模式
	interactiveCLI()
}
