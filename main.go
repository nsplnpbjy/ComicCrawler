package main

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const (
	BaseURL   = "https://comic.acgn.cc"
	UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36"
)

type Chapter struct {
	Title string
	URL   string
}

type Comic struct {
	Title    string
	URL      string
	Chapters []Chapter
}

type ImageInfo struct {
	URL      string
	PageNum  int
	FileName string
}

type ComicCrawler struct {
	client *http.Client
	debug  bool
}

func NewComicCrawler() *ComicCrawler {
	return &ComicCrawler{
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
		debug: false,
	}
}

func (c *ComicCrawler) SetDebug(debug bool) {
	c.debug = debug
}

func (c *ComicCrawler) fetchHTML(rawURL string) (*goquery.Document, error) {
	if c.debug {
		fmt.Printf("[DEBUG] fetchHTML 请求: %s\n", rawURL)
	}

	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Referer", BaseURL)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if c.debug {
		fmt.Printf("[DEBUG] 状态码: %d, 最终URL: %s\n", resp.StatusCode, resp.Request.URL)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, resp.Status)
	}

	return goquery.NewDocumentFromReader(resp.Body)
}

// 判断标题是否明显不是章节
func isLikelyNotChapterTitle(title string) bool {
	t := strings.ToLower(title)

	// 明显不是章节的关键词
	notChapterKeywords := []string{
		"随机漫画",
		"漫画评论",
		"上一页",
		"下一页",
		"上一話",
		"下一話",
		"上一话",
		"下一话",
		"相关漫画",
		"作者",
		"分类",
		"标签",
		"百科",
		"简介",
	}

	for _, kw := range notChapterKeywords {
		if strings.Contains(t, kw) {
			return true
		}
	}
	return false
}

// 解析漫画详情页（只认 URL）
func (c *ComicCrawler) ParseComicDetail(comicURL string) (*Comic, error) {
	doc, err := c.fetchHTML(comicURL)
	if err != nil {
		return nil, err
	}

	comic := &Comic{URL: comicURL}

	// 标题
	comic.Title = doc.Find("h1").First().Text()
	if comic.Title == "" {
		comic.Title = doc.Find("title").First().Text()
	}
	comic.Title = strings.TrimSpace(comic.Title)
	if comic.Title == "" {
		comic.Title = "未知漫画"
	}

	// 章节选择器：#comic_chapter a（不再依赖 view-）
	seen := make(map[string]bool)
	doc.Find("#comic_chapter a").Each(func(i int, s *goquery.Selection) {
		href, ok := s.Attr("href")
		if !ok {
			return
		}
		title := strings.TrimSpace(s.Text())
		if title == "" {
			return
		}

		// 构造章节绝对 URL
		chapterURL := href
		if strings.HasPrefix(href, "/") {
			chapterURL = BaseURL + href
		} else if !strings.HasPrefix(href, "http") {
			// 相对路径：相对 comicURL
			chapterURL = comicURL + "/" + href
		}

		// 去重
		if seen[chapterURL] {
			return
		}
		seen[chapterURL] = true

		// 标题过滤：只排除明显不是章节的情况
		if isLikelyNotChapterTitle(title) {
			return
		}

		comic.Chapters = append(comic.Chapters, Chapter{
			Title: title,
			URL:   chapterURL,
		})
	})

	return comic, nil
}

// 解析章节页面，从 _src 取图片 URL
func (c *ComicCrawler) ParseChapterPage(chapterURL string) ([]ImageInfo, error) {
	doc, err := c.fetchHTML(chapterURL)
	if err != nil {
		return nil, err
	}

	var images []ImageInfo
	pageIndex := 0

	doc.Find("#pic_list .pic").Each(func(i int, s *goquery.Selection) {
		src, ok := s.Attr("_src")
		if !ok || src == "" {
			return
		}
		pageNum := pageIndex + 1
		fileName := fmt.Sprintf("%03d.jpg", pageNum)

		images = append(images, ImageInfo{
			URL:      src,
			PageNum:  pageNum,
			FileName: fileName,
		})
		pageIndex++
	})

	return images, nil
}

func (c *ComicCrawler) downloadImage(imgURL, savePath string) error {
	req, err := http.NewRequest("GET", imgURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Referer", BaseURL)

	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载图片失败，状态码: %d", resp.StatusCode)
	}

	dir := filepath.Dir(savePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	file, err := os.Create(savePath)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = io.Copy(file, resp.Body)
	return err
}

func (c *ComicCrawler) downloadChapter(chapter Chapter, baseDir string, concurrency int) error {
	fmt.Printf("\n正在解析章节: %s\n", chapter.Title)

	images, err := c.ParseChapterPage(chapter.URL)
	if err != nil {
		return fmt.Errorf("解析章节失败: %v", err)
	}

	if len(images) == 0 {
		return fmt.Errorf("未找到图片")
	}

	fmt.Printf("找到 %d 张图片\n", len(images))

	chapterDir := filepath.Join(baseDir, sanitizeFileName(chapter.Title))
	if err := os.MkdirAll(chapterDir, 0755); err != nil {
		return err
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, concurrency)
	errChan := make(chan error, len(images))
	successCount := 0

	for _, img := range images {
		wg.Add(1)
		go func(imageInfo ImageInfo) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			savePath := filepath.Join(chapterDir, imageInfo.FileName)

			if _, err := os.Stat(savePath); err == nil {
				fmt.Printf("  [跳过] 第%d页已存在\n", imageInfo.PageNum)
				successCount++
				return
			}

			maxRetries := 3
			for retry := 0; retry < maxRetries; retry++ {
				if err := c.downloadImage(imageInfo.URL, savePath); err != nil {
					if retry < maxRetries-1 {
						fmt.Printf("  [重试%d] 第%d页下载失败: %v\n", retry+1, imageInfo.PageNum, err)
						time.Sleep(time.Second * time.Duration(retry+1))
						continue
					}
					errChan <- fmt.Errorf("第%d页下载失败: %v", imageInfo.PageNum, err)
					return
				}
				break
			}

			fmt.Printf("  [成功] 第%d页\n", imageInfo.PageNum)
			successCount++
			time.Sleep(200 * time.Millisecond)
		}(img)
	}

	wg.Wait()
	close(errChan)

	var downloadErrors []error
	for err := range errChan {
		downloadErrors = append(downloadErrors, err)
	}

	if len(downloadErrors) > 0 {
		return fmt.Errorf("%d张图片下载失败，成功: %d", len(downloadErrors), successCount)
	}

	fmt.Printf("章节下载完成，共 %d 页\n", successCount)
	return nil
}

func (c *ComicCrawler) downloadComic(comicURL string, outputDir string, concurrency int, startChapter, endChapter int) error {
	fmt.Println("\n=== 开始下载漫画 ===")

	comic, err := c.ParseComicDetail(comicURL)
	if err != nil {
		return fmt.Errorf("解析漫画失败: %v", err)
	}

	fmt.Printf("漫画标题: %s\n", comic.Title)
	fmt.Printf("总章节数: %d\n", len(comic.Chapters))

	comicDir := filepath.Join(outputDir, sanitizeFileName(comic.Title))
	if err := os.MkdirAll(comicDir, 0755); err != nil {
		return err
	}

	start := 0
	end := len(comic.Chapters) - 1

	if startChapter > 0 {
		start = startChapter - 1
		if start >= len(comic.Chapters) {
			start = 0
		}
	}

	if endChapter > 0 && endChapter < len(comic.Chapters) {
		end = endChapter - 1
	}

	fmt.Printf("下载范围: 第%d章 到 第%d章\n", start+1, end+1)

	successCount := 0
	for i := start; i <= end && i < len(comic.Chapters); i++ {
		chapter := comic.Chapters[i]
		fmt.Printf("\n[%d/%d] %s\n", i-start+1, end-start+1, chapter.Title)
		if err := c.downloadChapter(chapter, comicDir, concurrency); err != nil {
			fmt.Printf("  [错误] %v\n", err)
			continue
		}
		successCount++
	}

	fmt.Printf("\n=== 下载完成 ===\n")
	fmt.Printf("成功下载: %d/%d 章节\n", successCount, end-start+1)
	return nil
}

func sanitizeFileName(name string) string {
	re := regexp.MustCompile(`[<>:"/\\|?*]`)
	name = re.ReplaceAllString(name, "_")
	name = strings.TrimSpace(name)
	if len(name) > 200 {
		name = name[:200]
	}
	return name
}

func isValidComicURL(input string) bool {
	return strings.Contains(input, "comic.acgn.cc") && strings.Contains(input, "manhua-")
}

func interactiveCLI() {
	crawler := NewComicCrawler()
	reader := bufio.NewReader(os.Stdin)

	fmt.Println("╔══════════════════════════════════════════╗")
	fmt.Println("║     漫画下载器 - comic.acgn.cc          ║")
	fmt.Println("╚══════════════════════════════════════════╝")
	fmt.Println()
	fmt.Println("说明：")
	fmt.Println("  本程序只支持粘贴漫画详情页 URL，不再提供搜索功能。")
	fmt.Println("  请在浏览器中打开 comic.acgn.cc，找到漫画后复制详情页链接粘贴到本程序。")
	fmt.Println()

	for {
		fmt.Println("\n┌────────────────────────────────────────┐")
		fmt.Println("│ 请粘贴漫画详情页 URL（q 退出）：       │")
		fmt.Println("│ （示例：https://comic.acgn.cc/manhua-xxx.htm）│")
		fmt.Println("└────────────────────────────────────────┘")
		fmt.Print(">>> ")

		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(input)

		if input == "q" || input == "quit" || input == "exit" {
			fmt.Println("\n再见！")
			break
		}

		if input == "debug" {
			crawler.SetDebug(true)
			fmt.Println("调试模式已开启")
			continue
		}

		if input == "" {
			fmt.Println("输入不能为空")
			continue
		}

		if !isValidComicURL(input) {
			fmt.Println("无效的漫画详情页 URL，请确认链接格式类似：")
			fmt.Println("  https://comic.acgn.cc/manhua-xxx.htm")
			continue
		}

		selectedURL := input
		fmt.Println("\n检测到有效 URL，开始解析...")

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

func main() {
	if len(os.Args) > 1 {
		if os.Args[1] == "-h" || os.Args[1] == "--help" {
			printUsage()
			return
		}

		crawler := NewComicCrawler()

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

	interactiveCLI()
}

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
