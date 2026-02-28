package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// ComicCrawler 漫画爬虫核心对象
type ComicCrawler struct {
	client *http.Client // HTTP 客户端
	debug  bool         // 是否开启调试模式
}

// NewComicCrawler 创建新的爬虫实例
func NewComicCrawler() *ComicCrawler {
	return &ComicCrawler{
		client: &http.Client{
			Timeout: 30 * time.Second, // 设置请求超时时间
		},
		debug: false,
	}
}

// SetDebug 设置调试模式
func (c *ComicCrawler) SetDebug(debug bool) {
	c.debug = debug
}

// fetchHTML 发起 HTTP 请求并返回解析后的 goquery.Document
func (c *ComicCrawler) fetchHTML(rawURL string) (*goquery.Document, error) {
	if c.debug {
		fmt.Printf("[DEBUG] fetchHTML 请求: %s\n", rawURL)
	}

	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		return nil, err
	}

	// 设置必要的请求头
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

	// 使用 goquery 解析 HTML
	return goquery.NewDocumentFromReader(resp.Body)
}

// ParseComicDetail 解析漫画详情页，获取标题和章节列表
func (c *ComicCrawler) ParseComicDetail(comicURL string) (*Comic, error) {
	doc, err := c.fetchHTML(comicURL)
	if err != nil {
		return nil, err
	}

	comic := &Comic{URL: comicURL}

	// 提取标题
	comic.Title = doc.Find("h1").First().Text()
	if comic.Title == "" {
		comic.Title = doc.Find("title").First().Text()
	}
	comic.Title = strings.TrimSpace(comic.Title)
	if comic.Title == "" {
		comic.Title = "未知漫画"
	}

	// 提取章节列表
	seen := make(map[string]bool) // 用于 URL 去重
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
			chapterURL = comicURL + "/" + href
		}

		// 去重处理
		if seen[chapterURL] {
			return
		}
		seen[chapterURL] = true

		// 过滤非章节标题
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

// ParseChapterPage 解析章节页面，提取图片 URL
func (c *ComicCrawler) ParseChapterPage(chapterURL string) ([]ImageInfo, error) {
	doc, err := c.fetchHTML(chapterURL)
	if err != nil {
		return nil, err
	}

	var images []ImageInfo
	pageIndex := 0

	// 提取图片信息，关键选择器：#pic_list .pic
	doc.Find("#pic_list .pic").Each(func(i int, s *goquery.Selection) {
		src, ok := s.Attr("_src") // 注意：这里使用的是 _src 属性
		if !ok || src == "" {
			return
		}
		pageNum := pageIndex + 1
		fileName := fmt.Sprintf("%03d.jpg", pageNum) // 格式化文件名，如 001.jpg

		images = append(images, ImageInfo{
			URL:      src,
			PageNum:  pageNum,
			FileName: fileName,
		})
		pageIndex++
	})

	return images, nil
}

// downloadImage 下载单张图片到指定路径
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

	// 确保目录存在
	dir := filepath.Dir(savePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	// 创建文件并写入数据
	file, err := os.Create(savePath)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = io.Copy(file, resp.Body)
	return err
}

// downloadChapter 下载单个章节的所有图片
// concurrency: 并发下载线程数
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

	// 创建章节目录
	chapterDir := filepath.Join(baseDir, sanitizeFileName(chapter.Title))
	if err := os.MkdirAll(chapterDir, 0755); err != nil {
		return err
	}

	var wg sync.WaitGroup
	// 使用带缓冲的 channel 实现并发控制（信号量模式）
	sem := make(chan struct{}, concurrency)
	errChan := make(chan error, len(images))
	successCount := 0

	for _, img := range images {
		wg.Add(1)
		go func(imageInfo ImageInfo) {
			defer wg.Done()

			// 获取信号量
			sem <- struct{}{}
			defer func() { <-sem }() // 释放信号量

			savePath := filepath.Join(chapterDir, imageInfo.FileName)

			// 本地文件检查，跳过已下载内容
			if _, err := os.Stat(savePath); err == nil {
				fmt.Printf("  [跳过] 第%d页已存在\n", imageInfo.PageNum)
				successCount++
				return
			}

			// 重试机制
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
			time.Sleep(200 * time.Millisecond) // 避免请求过快
		}(img)
	}

	wg.Wait()
	close(errChan)

	// 收集错误信息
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

// downloadComic 下载整部漫画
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

	// 计算下载范围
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
